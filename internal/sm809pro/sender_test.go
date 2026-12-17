package sm809pro

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeTransport struct {
	setCalls   int
	getCalls   int
	setErr     error
	getErr     error
	acks       []byte
	replies    [][]byte
	lastSet    []byte
	lastReport byte
}

func (f *fakeTransport) SetFeature(id byte, data []byte) error {
	f.setCalls++
	f.lastReport = id
	f.lastSet = append([]byte(nil), data...)
	return f.setErr
}
func (f *fakeTransport) GetFeature(id byte, dataLen int) ([]byte, error) {
	f.getCalls++
	if f.getErr != nil {
		return nil, f.getErr
	}
	if len(f.replies) > 0 {
		b := f.replies[0]
		f.replies = f.replies[1:]
		return append([]byte(nil), b...), nil
	}
	if len(f.acks) > 0 {
		b := f.acks[0]
		f.acks = f.acks[1:]
		if b == 1 {
			return validAck(), nil
		}
	}
	return invalidAck(), nil
}

// validAck is the 32-byte acknowledgement shape seen in every capture:
// report ID 6, byte 1 = 1 and 30 zero bytes.
func validAck() []byte {
	b := make([]byte, CommandReportLen)
	b[0] = CommandReportID
	b[1] = 1
	return b
}

func invalidAck() []byte {
	b := make([]byte, CommandReportLen)
	b[0] = CommandReportID
	return b
}

func TestSendCommandAcknowledges(t *testing.T) {
	ft := &fakeTransport{acks: []byte{1}}
	if err := SendCommandTimed(context.Background(), ft, []byte{1, 2, 3}, 0, 0, 0, 3); err == nil {
		// A raw 3-byte command is invalid; construct a real packet.
	}
	ft = &fakeTransport{acks: []byte{1}}
	pkt := EncodeLighting(2, 0x00ffff, 0x42, 0x01, func() byte { return 2 })
	if err := SendCommandTimed(context.Background(), ft, pkt, 0, 0, 0, 3); err != nil {
		t.Fatal(err)
	}
	if ft.setCalls != 1 || ft.getCalls != 1 || ft.lastReport != CommandReportID || len(ft.lastSet) != CommandReportDataLen {
		t.Fatalf("transport calls = set %d get %d report %d data %d", ft.setCalls, ft.getCalls, ft.lastReport, len(ft.lastSet))
	}
}

func TestParseCommandAckAcceptsCapturedShape(t *testing.T) {
	if err := ParseCommandAck(validAck()); err != nil {
		t.Fatalf("captured acknowledgement shape rejected: %v", err)
	}
}

func TestParseCommandAckRejectsUnexpectedResponses(t *testing.T) {
	wrongID := validAck()
	wrongID[0] = 0x05
	nonZero := validAck()
	nonZero[2] = 0x01
	cases := []struct {
		name string
		raw  []byte
	}{
		{"empty", nil},
		{"short", []byte{CommandReportID, 1}},
		{"oversized", append(validAck(), 0)},
		{"wrong report ID", wrongID},
		{"not acknowledged", invalidAck()},
		{"non-zero payload", nonZero},
	}
	for _, tc := range cases {
		err := ParseCommandAck(tc.raw)
		if err == nil {
			t.Errorf("%s: accepted", tc.name)
			continue
		}
		if !errors.Is(err, ErrNoAck) {
			t.Errorf("%s: error %v does not wrap ErrNoAck", tc.name, err)
		}
	}
}

func TestSendCommandRejectsMalformedAcknowledgement(t *testing.T) {
	pkt := EncodeLOD(1, func() byte { return 5 })
	ft := &fakeTransport{replies: [][]byte{{CommandReportID, 1}, {CommandReportID, 1}, {CommandReportID, 1}}}
	err := SendCommandTimed(context.Background(), ft, pkt, 0, 0, 0, 3)
	if !errors.Is(err, ErrNoAck) {
		t.Fatalf("error = %v, want ErrNoAck", err)
	}
	if ft.getCalls != 3 {
		t.Fatalf("acknowledgement reads = %d, want 3", ft.getCalls)
	}
}

func TestSendCommandRetriesIdenticalSequenceAndPayload(t *testing.T) {
	ft := &fakeTransport{acks: []byte{0, 1}}
	pkt := EncodeLighting(2, 0x00ffff, 0x42, 0x01, func() byte { return 7 })
	if err := SendCommandTimed(context.Background(), ft, pkt, 0, 0, 0, 3); err != nil {
		t.Fatal(err)
	}
	if ft.setCalls != 2 || ft.getCalls != 2 {
		t.Fatalf("retry calls = set %d get %d", ft.setCalls, ft.getCalls)
	}
	first := append([]byte(nil), ft.lastSet...)
	if first[1] != 7 {
		t.Fatalf("sequence = %d, want 7", first[1])
	}
}

func TestSendCommandDoesNotReadAckAfterSetFailure(t *testing.T) {
	ft := &fakeTransport{setErr: errors.New("set failed"), acks: []byte{1, 1, 1}}
	pkt := EncodeLighting(2, 0x00ffff, 0x42, 0x01, func() byte { return 3 })
	if err := SendCommandTimed(context.Background(), ft, pkt, 0, 0, 0, 3); err == nil {
		t.Fatal("set failure was reported as success via a stale ack")
	}
	if ft.getCalls != 0 {
		t.Fatalf("GetFeature called %d times after SET_REPORT failures", ft.getCalls)
	}
	if ft.setCalls != 3 {
		t.Fatalf("set attempts = %d, want 3", ft.setCalls)
	}
}

func TestSendCommandReturnsNoAckAfterRetries(t *testing.T) {
	ft := &fakeTransport{}
	pkt := EncodeLighting(2, 0x00ffff, 0x42, 0x01, func() byte { return 3 })
	if err := SendCommandTimed(context.Background(), ft, pkt, 0, 0, 0, 3); !errors.Is(err, ErrNoAck) {
		t.Fatalf("error = %v, want ErrNoAck", err)
	}
	if ft.setCalls != 3 || ft.getCalls != 3 {
		t.Fatalf("calls = set %d get %d", ft.setCalls, ft.getCalls)
	}
}

func TestSendCommandHonoursCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ft := &fakeTransport{}
	pkt := EncodeLighting(2, 0x00ffff, 0x42, 0x01, func() byte { return 3 })
	if err := SendCommandTimed(ctx, ft, pkt, 5*time.Millisecond, 0, 0, 1); err == nil {
		t.Fatal("cancelled context did not stop the command")
	}
}

func TestIAPReadPacketIsReadOnly(t *testing.T) {
	b, err := IAPReadPacket(0x7C000, 128)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != IAPReportDataLen {
		t.Fatalf("payload length = %d", len(b))
	}
	if b[0] != 0 || b[2] != 0 {
		t.Fatal("IAP read packet set a write length or command byte")
	}
	if b[1] != 128 {
		t.Fatalf("read length = %d", b[1])
	}
	if b[4] != 0x07 || b[5] != 0xC0 || b[6] != 0x00 {
		t.Fatalf("address bytes = % X", b[4:7])
	}
	if _, err := IAPReadPacket(0x7C000, 0); err == nil {
		t.Fatal("zero IAP read length accepted")
	}
	if _, err := IAPReadPacket(0x7C000, 129); err == nil {
		t.Fatal("oversized IAP read length accepted")
	}
}

func TestReadIAPValidatesEchoAndReturnsData(t *testing.T) {
	pkt, _ := IAPReadPacket(0x7C000, 4)
	ft := &iapFake{resp: append([]byte{IAPReportID}, append(append([]byte(nil), pkt[:7]...), 1, 2, 3, 4)...)}
	out, err := ReadIAP(context.Background(), ft, 0x7C000, 4, 0)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != string([]byte{1, 2, 3, 4}) {
		t.Fatalf("data = % X", out)
	}
	if ft.setCalls != 1 || ft.getCalls != 1 {
		t.Fatalf("calls = %d/%d", ft.setCalls, ft.getCalls)
	}
	bad := &iapFake{resp: append([]byte{IAPReportID, 9, 9, 9, 9, 9, 9, 9}, 1, 2, 3, 4)}
	if _, err := ReadIAP(context.Background(), bad, 0x7C000, 4, 0); err == nil {
		t.Fatal("bad IAP echo accepted")
	}
}

type iapFake struct {
	setCalls int
	getCalls int
	resp     []byte
}

func (f *iapFake) SetFeature(id byte, data []byte) error {
	f.setCalls++
	return nil
}
func (f *iapFake) GetFeature(id byte, dataLen int) ([]byte, error) {
	f.getCalls++
	return append([]byte(nil), f.resp...), nil
}
