package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
)

// do sends one request to the Ollama API at host:port as the server sees
// it, over a fresh SSH channel. The caller closes the body.
func (s *Service) do(ctx context.Context, serverID, host string, port int, method, path string, body any) (*http.Response, error) {
	if err := checkAddr(host, port); err != nil {
		return nil, err
	}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, apperr.Wrap(apperr.Internal, "encode request", err)
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, baseURL(host, port)+path, rd)
	if err != nil {
		return nil, apperr.Wrap(apperr.Internal, "build request", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	addr := hostPort(host, port)
	client := &http.Client{Transport: &http.Transport{
		// Every request gets its own channel, closed with the body: no
		// connection is kept on the server between calls.
		DisableKeepAlives: true,
		Proxy:             nil,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return s.opt.Dial(ctx, serverID, addr)
		},
	}}
	resp, err := client.Do(req)
	if err != nil {
		return nil, mapErr(err, addr)
	}
	return resp, nil
}

// mapErr says why a request did not get an answer.
func mapErr(err error, addr string) error {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae
	}
	var oc *ssh.OpenChannelError
	if errors.As(err, &oc) && oc.Reason == ssh.Prohibited {
		return apperr.Wrap(apperr.OllamaNoForwarding,
			"the server's SSH does not allow port forwarding (AllowTcpForwarding)", err)
	}
	return apperr.Wrap(apperr.OllamaUnreachable, "nothing answers at "+addr+" on the server", err)
}

// notOllama says something answered at addr that is not Ollama's API.
func notOllama(addr string) error {
	return apperr.New(apperr.OllamaNotOllama, "the service at "+addr+" is not Ollama")
}

// Version is the version of the Ollama answering at host:port; it is also
// how an address is tested before it is added.
func (s *Service) Version(ctx context.Context, serverID, host string, port int) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, s.opt.ReadTimeout)
	defer cancel()
	return s.version(ctx, serverID, host, port)
}

func (s *Service) version(ctx context.Context, serverID, host string, port int) (string, error) {
	resp, err := s.do(ctx, serverID, host, port, http.MethodGet, "/api/version", nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close() //nolint:errcheck // read-only
	addr := hostPort(host, port)
	if resp.StatusCode != http.StatusOK {
		return "", notOllama(addr)
	}
	var v struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&v); err != nil {
		if ctx.Err() != nil {
			return "", mapErr(err, addr)
		}
		return "", notOllama(addr)
	}
	if v.Version == "" {
		return "", notOllama(addr)
	}
	return v.Version, nil
}
