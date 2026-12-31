package keyx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync"
	"time"

	"davish/internal/apperr"
	"davish/internal/sshkeys"
	"davish/internal/sync/api"
)

// Relay is the slot store between the two devices (davish-api's /v1/keyx).
type Relay interface {
	KeyxCreate(ctx context.Context, slot, verifier []byte) error
	KeyxClaim(ctx context.Context, slot, secret, claim []byte) error
	KeyxRead(ctx context.Context, slot, secret []byte) (api.KeyxSlot, error)
	KeyxPut(ctx context.Context, slot, secret, sealed []byte) error
	KeyxDelete(ctx context.Context, slot, secret []byte) error
}

// Lifetime matches the relay's slot.
const Lifetime = 3 * time.Minute

// Events the service reports, with the transfer's id.
const (
	EventClaimed  = "keyx:claimed"  // the computer: a phone claimed the code (Device)
	EventSecond   = "keyx:second"   // the computer: a second device read the code; ended
	EventSent     = "keyx:sent"     // the computer: the key is on its way
	EventReceived = "keyx:received" // the phone: the key is imported (Key)
	EventEnded    = "keyx:ended"    // either: expired, cancelled or failed (Reason)
)

// Event is what the UI is told.
type Event struct {
	ID     string            `json:"id"`
	Device string            `json:"device,omitempty"`
	Key    *sshkeys.LocalKey `json:"key,omitempty"`
	Reason string            `json:"reason,omitempty"`
	// Digits, on the receiving side of an Up transfer (ADR 0058), are what
	// to show for the person to type on the sending device.
	Digits string `json:"digits,omitempty"`
}

// Started is a transfer the computer offers: the QR text and when it ends.
type Started struct {
	ID      string `json:"id"`
	Code    string `json:"code"`
	Expires int64  `json:"expires"` // Unix milliseconds
}

// Receiving is the phone's side once it has claimed: the digits to show and
// the computer's name.
type Receiving struct {
	ID       string `json:"id"`
	Digits   string `json:"digits"`
	Computer string `json:"computer"`
}

// payload is what is sealed: the key file and the name it had.
type payload struct {
	Name string `json:"name"`
	Key  []byte `json:"key"`
}

type sending struct {
	offer  *Offer
	key    string
	cancel context.CancelFunc
}

// Uploading is the sending side of an Up transfer once it has claimed: the
// name of the device to send to.
type Uploading struct {
	ID       string `json:"id"`
	Computer string `json:"computer"`
}

type uploading struct {
	r      *Receiver
	t      Ticket
	key    string
	cancel context.CancelFunc
}

// Service runs transfers on one device.
type Service struct {
	relay  Relay
	name   string // this device's name, shown to the other side
	keyDir func() (string, error)
	emit   func(name string, e Event)
	poll   time.Duration

	mu      sync.Mutex
	sends   map[string]*sending
	recvs   map[string]context.CancelFunc
	awaits  map[string]*sending
	uploads map[string]*uploading
}

// NewService runs transfers through relay for the device called name.
// keyDir is where keys live (sshkeys.LocalDir); emit reports Events.
func NewService(relay Relay, name string, keyDir func() (string, error), emit func(string, Event)) *Service {
	return &Service{relay: relay, name: name, keyDir: keyDir, emit: emit, poll: 1500 * time.Millisecond,
		sends: map[string]*sending{}, recvs: map[string]context.CancelFunc{},
		awaits: map[string]*sending{}, uploads: map[string]*uploading{}}
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Offer starts sending the key named key (in keyDir) and returns the QR
// code. Nothing is sent until Confirm takes the phone's digits.
func (s *Service) Offer(ctx context.Context, key string) (Started, error) {
	if _, err := s.readKey(key); err != nil {
		return Started{}, err
	}
	o, err := NewOffer(s.name, nil)
	if err != nil {
		return Started{}, apperr.Wrap(apperr.InvalidInput, "this device's name cannot go in the code", err)
	}
	t := o.Ticket()
	if err := s.relay.KeyxCreate(ctx, t.Slot, t.Verifier()); err != nil {
		return Started{}, relayError(err)
	}
	id := newID()
	run, cancel := context.WithTimeout(context.WithoutCancel(ctx), Lifetime)
	s.mu.Lock()
	s.sends[id] = &sending{offer: o, key: key, cancel: cancel}
	s.mu.Unlock()
	go s.watchClaim(run, id, o)
	return Started{ID: id, Code: t.Encode(), Expires: time.Now().Add(Lifetime).UnixMilli()}, nil
}

// watchClaim waits for the phone's claim, and keeps watching for a second
// one until the key is sent.
func (s *Service) watchClaim(ctx context.Context, id string, o *Offer) {
	t := o.Ticket()
	claimed := false
	for {
		select {
		case <-ctx.Done():
			if s.drop(id) {
				_ = s.relay.KeyxDelete(context.WithoutCancel(ctx), t.Slot, t.Secret)
				reason := "expired"
				if errors.Is(ctx.Err(), context.Canceled) {
					reason = "cancelled"
				}
				s.emit(EventEnded, Event{ID: id, Reason: reason})
			}
			return
		case <-time.After(s.poll):
		}
		slot, err := s.relay.KeyxRead(ctx, t.Slot, t.Secret)
		if err != nil {
			continue
		}
		if slot.Second {
			s.end(ctx, id, EventSecond, Event{ID: id})
			return
		}
		if claimed || len(slot.Claim) == 0 {
			continue
		}
		var c Claim
		if json.Unmarshal(slot.Claim, &c) != nil || o.Accept(c) != nil {
			// Not a claim made from this code: whoever sent it never read it.
			s.end(ctx, id, EventEnded, Event{ID: id, Reason: "bad-claim"})
			return
		}
		claimed = true
		s.emit(EventClaimed, Event{ID: id, Device: c.Name})
	}
}

// Confirm takes the digits typed on the computer. Right: the key is sealed
// to that phone and put on the relay. Wrong: the number of tries left.
func (s *Service) Confirm(ctx context.Context, id, digits string) (int, error) {
	s.mu.Lock()
	snd := s.sends[id]
	s.mu.Unlock()
	if snd == nil {
		return 0, apperr.New(apperr.NotFound, "this transfer has ended")
	}
	err := snd.offer.Confirm(digits)
	switch {
	case errors.Is(err, ErrWrongDigits):
		return Attempts - snd.offer.tries, apperr.New(apperr.InvalidInput, "the digits do not match the phone's")
	case errors.Is(err, ErrTooManyTries):
		s.end(ctx, id, EventEnded, Event{ID: id, Reason: "too-many-tries"})
		return 0, apperr.New(apperr.InvalidInput, "too many wrong codes; the transfer has ended")
	case err != nil:
		return 0, apperr.New(apperr.InvalidInput, "no phone has claimed this code yet")
	}
	data, err := s.readKey(snd.key)
	if err != nil {
		s.end(ctx, id, EventEnded, Event{ID: id, Reason: "key-unreadable"})
		return 0, err
	}
	msg, _ := json.Marshal(payload{Name: snd.key, Key: data}) //nolint:errchkjson // a struct of a string and bytes
	clear(data)
	sealed, err := snd.offer.Seal(msg, nil)
	clear(msg)
	if err != nil {
		s.end(ctx, id, EventEnded, Event{ID: id, Reason: "seal"})
		return 0, apperr.Wrap(apperr.Internal, "cannot seal the key", err)
	}
	t := snd.offer.Ticket()
	if err := s.relay.KeyxPut(ctx, t.Slot, t.Secret, sealed); err != nil {
		s.end(ctx, id, EventEnded, Event{ID: id, Reason: "relay"})
		return 0, relayError(err)
	}
	snd.offer.Spend()
	// The phone deletes the slot once it has the key; the relay drops it at
	// the end of its life otherwise. Nothing more to watch here.
	s.mu.Lock()
	delete(s.sends, id)
	s.mu.Unlock()
	snd.cancel()
	s.emit(EventSent, Event{ID: id})
	return Attempts, nil
}

// Cancel ends a transfer from either side, in either direction.
func (s *Service) Cancel(id string) {
	s.mu.Lock()
	snd, rcv, aw, up := s.sends[id], s.recvs[id], s.awaits[id], s.uploads[id]
	s.mu.Unlock()
	if snd != nil {
		snd.cancel()
	}
	if rcv != nil {
		rcv()
	}
	if aw != nil {
		aw.cancel()
	}
	if up != nil {
		up.cancel()
	}
}

// end stops a send, deletes its slot and reports name.
func (s *Service) end(ctx context.Context, id, name string, e Event) {
	s.mu.Lock()
	snd := s.sends[id]
	delete(s.sends, id)
	s.mu.Unlock()
	if snd == nil {
		return
	}
	snd.offer.Spend()
	t := snd.offer.Ticket()
	_ = s.relay.KeyxDelete(context.WithoutCancel(ctx), t.Slot, t.Secret)
	snd.cancel()
	s.emit(name, e)
}

func (s *Service) drop(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if snd, ok := s.sends[id]; ok {
		snd.offer.Spend()
		delete(s.sends, id)
		return true
	}
	return false
}

// readKey reads the private key file name in keyDir, through a root so a
// link cannot lead it out of the folder.
func (s *Service) readKey(name string) ([]byte, error) {
	dir, err := s.keyDir()
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, apperr.Wrap(apperr.FSPermissionDenied, "cannot open the keys folder", err)
	}
	defer root.Close() //nolint:errcheck // read-only
	if !sshkeys.ValidName(name) {
		return nil, apperr.New(apperr.InvalidInput, "not a key file name")
	}
	data, err := root.ReadFile(name)
	if err != nil {
		return nil, apperr.Wrap(apperr.ConnKeyUnreadable, "cannot read the key", err)
	}
	if len(data) > MaxKey-256 {
		return nil, apperr.New(apperr.ConnKeyUnreadable, "the file is too large for a private key")
	}
	return data, nil
}

// Receive claims a scanned code from the phone and returns the digits to
// show. The key arrives once the person types them on the computer; it is
// imported into keyDir and EventReceived carries it.
func (s *Service) Receive(ctx context.Context, code string) (Receiving, error) {
	t, err := ParseTicket(code)
	if err != nil {
		return Receiving{}, apperr.New(apperr.InvalidInput, "not a key transfer code")
	}
	if t.Up {
		// The other device waits for a key from this one (ADR 0058).
		return Receiving{}, apperr.New(apperr.InvalidInput, "this code is for sending a key, not receiving one")
	}
	r, c, err := NewReceiver(t, s.name, nil)
	if err != nil {
		return Receiving{}, apperr.Wrap(apperr.InvalidInput, "this device's name cannot go in the claim", err)
	}
	claim, _ := json.Marshal(c) //nolint:errchkjson // a struct of bytes and a string
	if err := s.relay.KeyxClaim(ctx, t.Slot, t.Secret, claim); err != nil {
		return Receiving{}, relayError(err)
	}
	id := newID()
	run, cancel := context.WithTimeout(context.WithoutCancel(ctx), Lifetime)
	s.mu.Lock()
	s.recvs[id] = cancel
	s.mu.Unlock()
	go s.watchKey(run, id, t, r)
	return Receiving{ID: id, Digits: r.Digits(), Computer: t.Name}, nil
}

func (s *Service) watchKey(ctx context.Context, id string, t Ticket, r *Receiver) {
	defer func() {
		s.mu.Lock()
		if cancel := s.recvs[id]; cancel != nil {
			cancel()
		}
		delete(s.recvs, id)
		s.mu.Unlock()
	}()
	for {
		select {
		case <-ctx.Done():
			reason := "expired"
			if errors.Is(ctx.Err(), context.Canceled) {
				reason = "cancelled"
			}
			s.emit(EventEnded, Event{ID: id, Reason: reason})
			return
		case <-time.After(s.poll):
		}
		slot, err := s.relay.KeyxRead(ctx, t.Slot, t.Secret)
		var ae *api.Error
		if errors.As(err, &ae) && ae.Status == 404 {
			// The computer ended it: cancelled, a second device, or wrong digits.
			s.emit(EventEnded, Event{ID: id, Reason: "ended"})
			return
		}
		if err != nil || len(slot.Sealed) == 0 {
			continue
		}
		msg, err := r.Open(slot.Sealed)
		_ = s.relay.KeyxDelete(context.WithoutCancel(ctx), t.Slot, t.Secret)
		if err != nil {
			s.emit(EventEnded, Event{ID: id, Reason: "bad-key"})
			return
		}
		var p payload
		if json.Unmarshal(msg, &p) != nil {
			clear(msg)
			s.emit(EventEnded, Event{ID: id, Reason: "bad-key"})
			return
		}
		clear(msg)
		k, err := s.importKey(p)
		clear(p.Key)
		if err != nil {
			s.emit(EventEnded, Event{ID: id, Reason: "import"})
			return
		}
		s.emit(EventReceived, Event{ID: id, Key: &k})
		return
	}
}

// importKey saves the key under its name, or name-2, name-3… when taken.
func (s *Service) importKey(p payload) (sshkeys.LocalKey, error) {
	dir, err := s.keyDir()
	if err != nil {
		return sshkeys.LocalKey{}, err
	}
	name := p.Name
	if !sshkeys.ValidName(name) {
		name = "id_from_computer"
	}
	for i := 1; i <= 20; i++ {
		try := name
		if i > 1 {
			try = name + "-" + strconv.Itoa(i)
		}
		k, err := sshkeys.ImportLocal(dir, try, p.Key)
		var ae *apperr.Error
		if errors.As(err, &ae) && ae.Code == apperr.FSExists {
			continue
		}
		return k, err
	}
	return sshkeys.LocalKey{}, fmt.Errorf("keyx: no free name for %s", name)
}

// relayError says the relay could not be reached or refused, without
// anything about the transfer.
func relayError(err error) error {
	return apperr.Wrap(apperr.KeyxRelayFailed, "davish.app could not pass the key", err)
}

// ---------- the other direction (ADR 0058) ----------

// Await starts receiving a key on this device: the code to show. The device
// that scans it sends, after its person types the digits shown here.
func (s *Service) Await(ctx context.Context) (Started, error) {
	o, err := NewAwait(s.name, nil)
	if err != nil {
		return Started{}, apperr.Wrap(apperr.InvalidInput, "this device's name cannot go in the code", err)
	}
	t := o.Ticket()
	if err := s.relay.KeyxCreate(ctx, t.Slot, t.Verifier()); err != nil {
		return Started{}, relayError(err)
	}
	id := newID()
	run, cancel := context.WithTimeout(context.WithoutCancel(ctx), Lifetime)
	s.mu.Lock()
	s.awaits[id] = &sending{offer: o, cancel: cancel}
	s.mu.Unlock()
	go s.watchUpload(run, id, o)
	return Started{ID: id, Code: t.Encode(), Expires: time.Now().Add(Lifetime).UnixMilli()}, nil
}

// watchUpload waits for the sender's claim (then shows the digits), keeps
// watching for a second one, and imports the key once it is sealed here.
func (s *Service) watchUpload(ctx context.Context, id string, o *Offer) {
	t := o.Ticket()
	claimed := false
	finish := func(name string, e Event) {
		s.mu.Lock()
		aw := s.awaits[id]
		delete(s.awaits, id)
		s.mu.Unlock()
		if aw == nil {
			return
		}
		aw.offer.Spend()
		_ = s.relay.KeyxDelete(context.WithoutCancel(ctx), t.Slot, t.Secret)
		aw.cancel()
		s.emit(name, e)
	}
	for {
		select {
		case <-ctx.Done():
			reason := "expired"
			if errors.Is(ctx.Err(), context.Canceled) {
				reason = "cancelled"
			}
			finish(EventEnded, Event{ID: id, Reason: reason})
			return
		case <-time.After(s.poll):
		}
		slot, err := s.relay.KeyxRead(ctx, t.Slot, t.Secret)
		var ae *api.Error
		if errors.As(err, &ae) && ae.Status == 404 {
			// The sender ended it: cancelled or too many wrong codes.
			finish(EventEnded, Event{ID: id, Reason: "ended"})
			return
		}
		if err != nil {
			continue
		}
		if slot.Second {
			finish(EventSecond, Event{ID: id})
			return
		}
		if !claimed {
			if len(slot.Claim) == 0 {
				continue
			}
			var c Claim
			if json.Unmarshal(slot.Claim, &c) != nil || o.Accept(c) != nil {
				finish(EventEnded, Event{ID: id, Reason: "bad-claim"})
				return
			}
			claimed = true
			s.emit(EventClaimed, Event{ID: id, Device: c.Name, Digits: o.Digits()})
			continue
		}
		if len(slot.Sealed) == 0 {
			continue
		}
		msg, err := o.Open(slot.Sealed)
		if err != nil {
			finish(EventEnded, Event{ID: id, Reason: "bad-key"})
			return
		}
		var p payload
		if json.Unmarshal(msg, &p) != nil {
			clear(msg)
			finish(EventEnded, Event{ID: id, Reason: "bad-key"})
			return
		}
		clear(msg)
		k, err := s.importKey(p)
		clear(p.Key)
		if err != nil {
			finish(EventEnded, Event{ID: id, Reason: "import"})
			return
		}
		finish(EventReceived, Event{ID: id, Key: &k})
		return
	}
}

// SendTo claims an Up code scanned on this device, to send the key named
// key once the person types the digits the other device shows.
func (s *Service) SendTo(ctx context.Context, code, key string) (Uploading, error) {
	t, err := ParseTicket(code)
	if err != nil || !t.Up {
		return Uploading{}, apperr.New(apperr.InvalidInput, "not a code to send a key to")
	}
	if _, err := s.readKey(key); err != nil {
		return Uploading{}, err
	}
	r, c, err := NewReceiver(t, s.name, nil)
	if err != nil {
		return Uploading{}, apperr.Wrap(apperr.InvalidInput, "this device's name cannot go in the claim", err)
	}
	claim, _ := json.Marshal(c) //nolint:errchkjson // a struct of bytes and a string
	if err := s.relay.KeyxClaim(ctx, t.Slot, t.Secret, claim); err != nil {
		return Uploading{}, relayError(err)
	}
	id := newID()
	run, cancel := context.WithTimeout(context.WithoutCancel(ctx), Lifetime)
	s.mu.Lock()
	s.uploads[id] = &uploading{r: r, t: t, key: key, cancel: cancel}
	s.mu.Unlock()
	go func() {
		<-run.Done()
		s.mu.Lock()
		_, still := s.uploads[id]
		delete(s.uploads, id)
		s.mu.Unlock()
		if still {
			reason := "expired"
			if errors.Is(run.Err(), context.Canceled) {
				reason = "cancelled"
			}
			_ = s.relay.KeyxDelete(context.WithoutCancel(ctx), t.Slot, t.Secret)
			s.emit(EventEnded, Event{ID: id, Reason: reason})
		}
	}()
	return Uploading{ID: id, Computer: t.Name}, nil
}

// SendConfirm takes the digits typed on the sending device. Right: the key
// is sealed to the device that showed the code. Wrong: the tries left.
func (s *Service) SendConfirm(ctx context.Context, id, typed string) (int, error) {
	s.mu.Lock()
	up := s.uploads[id]
	s.mu.Unlock()
	if up == nil {
		return 0, apperr.New(apperr.NotFound, "this transfer has ended")
	}
	stop := func(reason string) {
		s.mu.Lock()
		delete(s.uploads, id)
		s.mu.Unlock()
		up.r.Spend()
		_ = s.relay.KeyxDelete(context.WithoutCancel(ctx), up.t.Slot, up.t.Secret)
		up.cancel()
		if reason != "" {
			s.emit(EventEnded, Event{ID: id, Reason: reason})
		}
	}
	err := up.r.Confirm(typed)
	switch {
	case errors.Is(err, ErrWrongDigits):
		return Attempts - up.r.Tries(), apperr.New(apperr.InvalidInput, "the digits do not match the other device's")
	case err != nil:
		stop("too-many-tries")
		return 0, apperr.New(apperr.InvalidInput, "too many wrong codes; the transfer has ended")
	}
	data, err := s.readKey(up.key)
	if err != nil {
		stop("key-unreadable")
		return 0, err
	}
	msg, _ := json.Marshal(payload{Name: up.key, Key: data}) //nolint:errchkjson // a struct of a string and bytes
	clear(data)
	sealed, err := up.r.Seal(msg, nil)
	clear(msg)
	if err != nil {
		stop("seal")
		return 0, apperr.Wrap(apperr.Internal, "cannot seal the key", err)
	}
	if err := s.relay.KeyxPut(ctx, up.t.Slot, up.t.Secret, sealed); err != nil {
		stop("relay")
		return 0, relayError(err)
	}
	up.r.Spend()
	// The receiving device deletes the slot once it has the key.
	s.mu.Lock()
	delete(s.uploads, id)
	s.mu.Unlock()
	up.cancel()
	s.emit(EventSent, Event{ID: id})
	return Attempts, nil
}
