package ollama

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"time"

	"davish/internal/apperr"
	"davish/internal/audit"
)

// maxJSON bounds a JSON answer read whole, such as a model list.
const maxJSON = 8 << 20

// Model is one model an instance has.
type Model struct {
	Name string `json:"name"`
	// Size is its bytes on disk.
	Size int64 `json:"size"`
	// Modified is when it was pulled or changed, RFC 3339 as Ollama sends it.
	Modified string `json:"modified"`
	Family   string `json:"family"`
	// Params is its parameter count as Ollama writes it, "3.2B".
	Params string `json:"params"`
	// Quant is its quantization, "Q4_K_M".
	Quant string `json:"quant"`
	// Loaded is set while it is in memory.
	Loaded bool `json:"loaded"`
	// VRAM is its bytes in GPU memory while loaded.
	VRAM int64 `json:"vram"`
}

// Models lists the models of the instance at host:port, marking those
// loaded in memory. An instance too old for /api/ps lists none as loaded.
func (s *Service) Models(ctx context.Context, serverID, host string, port int) ([]Model, error) {
	ctx, cancel := context.WithTimeout(ctx, s.opt.ReadTimeout)
	defer cancel()
	var tags struct {
		Models []struct {
			Name       string `json:"name"`
			Size       int64  `json:"size"`
			ModifiedAt string `json:"modified_at"`
			Details    struct {
				Family            string `json:"family"`
				ParameterSize     string `json:"parameter_size"`
				QuantizationLevel string `json:"quantization_level"`
			} `json:"details"`
		} `json:"models"`
	}
	if err := s.getJSON(ctx, serverID, host, port, "/api/tags", &tags); err != nil {
		return nil, err
	}
	var ps struct {
		Models []struct {
			Name     string `json:"name"`
			SizeVRAM int64  `json:"size_vram"`
		} `json:"models"`
	}
	loaded := map[string]int64{}
	if s.getJSON(ctx, serverID, host, port, "/api/ps", &ps) == nil {
		for _, m := range ps.Models {
			loaded[m.Name] = m.SizeVRAM
		}
	}
	out := make([]Model, 0, len(tags.Models))
	for _, m := range tags.Models {
		vram, on := loaded[m.Name]
		out = append(out, Model{
			Name: m.Name, Size: m.Size, Modified: m.ModifiedAt, Family: m.Details.Family,
			Params: m.Details.ParameterSize, Quant: m.Details.QuantizationLevel, Loaded: on, VRAM: vram,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Delete removes a model from the instance and records the request in the
// Command log as DeleteLine writes it.
func (s *Service) Delete(ctx context.Context, serverID, host string, port int, model string) error {
	line, err := DeleteLine(host, port, model)
	if err != nil {
		return err
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, s.opt.ReadTimeout)
	defer cancel()
	err = s.send(ctx, serverID, host, port, http.MethodDelete, "/api/delete", modelBody{Model: model})
	s.record(serverID, line, start, err)
	return err
}

// getJSON reads one JSON answer into out.
func (s *Service) getJSON(ctx context.Context, serverID, host string, port int, path string, out any) error {
	resp, err := s.do(ctx, serverID, host, port, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck // read-only
	if resp.StatusCode/100 != 2 {
		return apiError(resp, hostPort(host, port))
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxJSON)).Decode(out); err != nil {
		if ctx.Err() != nil {
			return mapErr(err, hostPort(host, port))
		}
		return notOllama(hostPort(host, port))
	}
	return nil
}

// send makes a request whose answer only matters for its status.
func (s *Service) send(ctx context.Context, serverID, host string, port int, method, path string, body any) error {
	resp, err := s.do(ctx, serverID, host, port, method, path, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck // nothing to read
	if resp.StatusCode/100 != 2 {
		return apiError(resp, hostPort(host, port))
	}
	return nil
}

// apiError is Ollama's own error text from an answer that is not 2xx, or,
// when it has none, a sign that the service is not Ollama.
func apiError(resp *http.Response, addr string) error {
	var e struct {
		Error string `json:"error"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&e) == nil && e.Error != "" {
		return apperr.New(apperr.OllamaFailed, e.Error)
	}
	return notOllama(addr)
}

// record adds a change to the Command log: exit 0 when it worked, -1 when
// it was cancelled, 1 otherwise.
func (s *Service) record(serverID, line string, start time.Time, err error) {
	exit := 0
	switch {
	case errors.Is(err, context.Canceled):
		exit = -1
	case err != nil:
		exit = 1
	}
	s.log.Add(audit.Entry{
		Time: start.UnixMilli(), ServerID: serverID, App: app, Command: line,
		Exit: exit, DurMs: time.Since(start).Milliseconds(), Mutating: true,
	})
}
