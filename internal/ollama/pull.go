package ollama

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"sync"
	"time"

	"davish/internal/apperr"
	"davish/internal/events"
)

// PullProgress is where a pull stands, sent as ollama:pull.
type PullProgress struct {
	// Key names the pull: serverID|host:port|model.
	Key      string `json:"key"`
	ServerID string `json:"serverID"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Model    string `json:"model"`
	// Status is Ollama's own text ("pulling manifest"), "starting" at first.
	Status string `json:"status"`
	// Completed and Total are bytes, summed over the layers seen so far.
	Completed int64         `json:"completed"`
	Total     int64         `json:"total"`
	Done      bool          `json:"done"`
	Canceled  bool          `json:"canceled,omitempty"`
	Error     *apperr.Error `json:"error,omitempty"`
}

// pull is one running pull.
type pull struct {
	cancel context.CancelFunc

	mu sync.Mutex
	p  PullProgress
}

func (p *pull) state() PullProgress {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.p
}

func (p *pull) set(status string, completed, total int64) PullProgress {
	p.mu.Lock()
	defer p.mu.Unlock()
	if status != "" {
		p.p.Status = status
	}
	p.p.Completed, p.p.Total = completed, total
	return p.p
}

// finish marks the pull over, by err.
func (p *pull) finish(err error) PullProgress {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.p.Done = true
	switch {
	case err == nil:
		p.p.Status = "success"
	case errors.Is(err, context.Canceled):
		p.p.Canceled = true
	default:
		var ae *apperr.Error
		if !errors.As(err, &ae) {
			ae = apperr.Wrap(apperr.Internal, "pull failed", err)
		}
		p.p.Error = ae
	}
	return p.p
}

func pullKey(serverID, host string, port int, model string) string {
	return serverID + "|" + hostPort(host, port) + "|" + model
}

// Pull starts pulling model into the instance at host:port and returns at
// once; ollama:pull events tell how it goes. It runs until it ends, is
// cancelled or Davish quits, whatever window started it. Pulling a model
// already being pulled there returns that pull.
func (s *Service) Pull(serverID, host string, port int, model string) (PullProgress, error) {
	line, err := PullLine(host, port, model)
	if err != nil {
		return PullProgress{}, err
	}
	key := pullKey(serverID, host, port, model)
	s.mu.Lock()
	if p, ok := s.pulls[key]; ok {
		s.mu.Unlock()
		return p.state(), nil
	}
	ctx, cancel := context.WithCancel(s.ctx)
	p := &pull{cancel: cancel, p: PullProgress{
		Key: key, ServerID: serverID, Host: host, Port: port, Model: model, Status: "starting",
	}}
	s.pulls[key] = p
	s.mu.Unlock()
	// The state as it starts, read before the pull runs: a pull that ends
	// at once must not answer the call that started it as done.
	st := p.state()
	go s.runPull(ctx, p, line)
	return st, nil
}

// Pulls lists the pulls running on a server.
func (s *Service) Pulls(serverID string) []PullProgress {
	s.mu.Lock()
	out := []PullProgress{}
	for _, p := range s.pulls {
		if st := p.state(); st.ServerID == serverID {
			out = append(out, st)
		}
	}
	s.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// CancelPull stops a pull; Ollama keeps what it downloaded, so pulling
// again resumes.
func (s *Service) CancelPull(key string) {
	s.mu.Lock()
	p := s.pulls[key]
	s.mu.Unlock()
	if p != nil {
		p.cancel()
	}
}

func (s *Service) runPull(ctx context.Context, p *pull, line string) {
	defer p.cancel()
	start := time.Now()
	st := p.state()
	err := s.streamPull(ctx, p)
	if err != nil && ctx.Err() != nil {
		err = context.Canceled
	}
	s.mu.Lock()
	delete(s.pulls, st.Key)
	s.mu.Unlock()
	s.emit.Emit(events.OllamaPull, p.finish(err))
	s.record(st.ServerID, line, start, err)
}

// pullLine is one line of Ollama's pull stream.
type pullLine struct {
	Status    string `json:"status"`
	Digest    string `json:"digest"`
	Total     int64  `json:"total"`
	Completed int64  `json:"completed"`
	Error     string `json:"error"`
}

// streamPull reads the pull stream until "success", an error or its end.
func (s *Service) streamPull(ctx context.Context, p *pull) error {
	st := p.state()
	resp, err := s.do(ctx, st.ServerID, st.Host, st.Port, http.MethodPost, "/api/pull", modelBody{Model: st.Model})
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck // read to the end or cancelled
	if resp.StatusCode/100 != 2 {
		return apiError(resp, hostPort(st.Host, st.Port))
	}
	type layer struct{ total, completed int64 }
	layers := map[string]layer{}
	var last time.Time
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		var l pullLine
		if json.Unmarshal(sc.Bytes(), &l) != nil {
			continue
		}
		if l.Error != "" {
			return apperr.New(apperr.OllamaFailed, l.Error)
		}
		if l.Digest != "" {
			layers[l.Digest] = layer{l.Total, l.Completed}
		}
		var completed, total int64
		for _, ly := range layers {
			completed += ly.completed
			total += ly.total
		}
		now := p.set(l.Status, completed, total)
		if l.Status == "success" {
			return nil
		}
		if last.IsZero() || time.Since(last) >= s.opt.PullEvery {
			last = time.Now()
			s.emit.Emit(events.OllamaPull, now)
		}
	}
	return apperr.Wrap(apperr.OllamaUnreachable, "the connection to Ollama ended during the pull", sc.Err())
}
