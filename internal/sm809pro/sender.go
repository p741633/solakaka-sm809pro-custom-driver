package sm809pro

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Transport is the feature-report channel implemented by the Linux hidraw
// backend. SetFeature receives the report ID and payload separately;
// GetFeature returns the full response including the report ID.
type Transport interface {
	SetFeature(reportID byte, data []byte) error
	GetFeature(reportID byte, dataLen int) ([]byte, error)
}

// ErrNoAck means the firmware never returned the documented acknowledgement
// (byte 1 of feature report 6 equal to 1) after the retries.
var ErrNoAck = errors.New("the mouse did not acknowledge the command")

// ParseCommandAck validates the firmware acknowledgement for a command. Every
// captured SET_REPORT(6) completion (USBPcap 01-73, both wired and receiver)
// returns exactly the 32-byte feature report
//
//	06 01 00 ... 00
//
// so a short or oversized response, a different report ID, a non-1 ack byte or
// unexpected non-zero payload bytes are not accepted as a valid acknowledgement.
func ParseCommandAck(raw []byte) error {
	if len(raw) != CommandReportLen {
		return fmt.Errorf("%w: acknowledgement length %d bytes, want %d",
			ErrNoAck, len(raw), CommandReportLen)
	}
	if raw[0] != CommandReportID {
		return fmt.Errorf("%w: acknowledgement report ID 0x%02x, want 0x%02x",
			ErrNoAck, raw[0], CommandReportID)
	}
	if raw[1] != 1 {
		return fmt.Errorf("%w: acknowledgement status byte 0x%02x, want 0x01",
			ErrNoAck, raw[1])
	}
	for i := 2; i < len(raw); i++ {
		if raw[i] != 0 {
			return fmt.Errorf("%w: unexpected acknowledgement payload byte %d = 0x%02x",
				ErrNoAck, i, raw[i])
		}
	}
	return nil
}

// SendCommand sends one command packet and waits for the firmware
// acknowledgement. Retries resend the identical packet with the identical
// sequence number; the firmware ignores a command whose sequence equals the
// previous one, which is why this retry is safe.
func SendCommand(ctx context.Context, t Transport, packet []byte) error {
	return SendCommandTimed(ctx, t, packet, 100*time.Millisecond, 50*time.Millisecond, 60*time.Millisecond, 3)
}

// SendCommandTimed is the testable form. base/step are the increasing pause
// before each attempt, ackDelay is the pause before reading the ack, and
// attempts is the retry count.
func SendCommandTimed(ctx context.Context, t Transport, packet []byte, base, step, ackDelay time.Duration, attempts int) error {
	wire, err := WirePayload(packet)
	if err != nil {
		return err
	}
	if attempts < 1 {
		attempts = 1
	}
	var last error
	for i := 0; i < attempts; i++ {
		if base+step*time.Duration(i) > 0 {
			if err := sleepContext(ctx, base+step*time.Duration(i)); err != nil {
				return err
			}
		}
		if err := t.SetFeature(CommandReportID, wire); err != nil {
			last = err
			// Do not read a possibly stale acknowledgement from an earlier
			// command after this SET_REPORT failed. Retrying the identical
			// sequence is safe; treating the old ack as this command's would
			// not be.
			continue
		}
		if ackDelay > 0 {
			if err := sleepContext(ctx, ackDelay); err != nil {
				return err
			}
		}
		resp, err := t.GetFeature(CommandReportID, CommandReportDataLen)
		if err != nil {
			last = err
			continue
		}
		if err := ParseCommandAck(resp); err != nil {
			last = err
			continue
		}
		return nil
	}
	if last == nil {
		last = ErrNoAck
	}
	return last
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			return nil
		}
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
