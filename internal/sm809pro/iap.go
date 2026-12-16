package sm809pro

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const (
	IAPReadChunk = 128
	IAPDelay     = 5 * time.Millisecond
)

// IAPReadPacket builds the payload (after report ID 0xBF) for a read-only IAP
// request. It hard-codes write length 0 and command 0; the only operation the
// Linux application can perform on this channel is reading. The firmware only
// executes the command byte when both length bytes are zero, so a payload that
// prevents those conditions is the safety property that matters here.
func IAPReadPacket(addr uint32, n int) ([]byte, error) {
	if n < 1 || n > IAPReadChunk {
		return nil, fmt.Errorf("IAP read length %d is outside 1..%d", n, IAPReadChunk)
	}
	if addr > 0xFFFFFF {
		return nil, fmt.Errorf("IAP address 0x%X is outside 24 bits", addr)
	}
	b := make([]byte, IAPReportDataLen)
	b[0] = 0 // write length: MUST stay zero
	b[1] = byte(n)
	b[2] = 0 // command: never executed by a read request
	b[3] = 0
	b[4] = byte(addr >> 16)
	b[5] = byte(addr >> 8)
	b[6] = byte(addr)
	if b[0] != 0 || b[2] != 0 {
		panic("unsafe IAP packet")
	}
	return b, nil
}

// ReadIAP sends one read-only IAP request and returns exactly n bytes.
// It rejects any response whose header does not echo the request; that would
// mean the channel is not the handler the protocol expects.
func ReadIAP(ctx context.Context, t Transport, addr uint32, n int, delay time.Duration) ([]byte, error) {
	req, err := IAPReadPacket(addr, n)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := t.SetFeature(IAPReportID, req); err != nil {
		return nil, err
	}
	if delay > 0 {
		if err := sleepContext(ctx, delay); err != nil {
			return nil, err
		}
	}
	resp, err := t.GetFeature(IAPReportID, IAPReportDataLen)
	if err != nil {
		return nil, err
	}
	if len(resp) < 8+n {
		return nil, fmt.Errorf("IAP response is too short: %d bytes (need %d)", len(resp), 8+n)
	}
	if resp[0] != IAPReportID {
		return nil, fmt.Errorf("IAP response report ID 0x%02x", resp[0])
	}
	for i := 1; i < 8; i++ {
		if resp[i] != req[i-1] {
			return nil, fmt.Errorf("IAP response header did not echo the request at byte %d", i)
		}
	}
	return append([]byte(nil), resp[8:8+n]...), nil
}

// IAPRequestError identifies an unsafe or malformed IAP request.
var IAPRequestError = errors.New("invalid IAP read request")
