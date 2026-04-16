package proxies

import (
	"errors"
	"regexp"
	"sync"
	"time"
)

var (
	authPacketRe = regexp.MustCompile(`^\\auth\\\\pid\\(\d*)\\ch\\(.*)\\resp\\(.*)\\ip\\(-?\d*)\\skey\\(\d*)\\reqproof\\1\\$`)
	clientRespRe = regexp.MustCompile(`^[0-9a-f]{72}$`)

	errAuthPackerNotParsed     = errors.New("could not parse auth packet")
	errClientResponseNotParsed = errors.New("could not parse client response")
)

type response struct {
	KeyHash         string
	ClientToken     string
	ValidationToken string
}

type authRequest struct {
	Ch       string
	Resp     string
	IP       string
	SKey     string
	Response response
}

func parseAuthRequest(data []byte) (*authRequest, error) {
	matches := authPacketRe.FindStringSubmatch(string(data))
	if matches == nil {
		return nil, errAuthPackerNotParsed
	}

	r := &authRequest{
		Ch:   matches[2],
		Resp: matches[3],
		IP:   matches[4],
		SKey: matches[5],
	}

	if !clientRespRe.MatchString(r.Resp) {
		return r, errClientResponseNotParsed
	}

	r.Response = response{
		KeyHash:         r.Resp[:32],
		ClientToken:     r.Resp[32:40],
		ValidationToken: r.Resp[40:72],
	}

	return r, nil
}

type requestsPool struct {
	requests    map[string]time.Time
	timeout     time.Duration
	maxRequests int
	mutex       sync.Mutex
}

func newRequestsPool(timeout time.Duration, maxRequests int) *requestsPool {
	return &requestsPool{
		requests:    make(map[string]time.Time),
		timeout:     timeout,
		maxRequests: maxRequests,
	}
}

func (rp *requestsPool) checkAndAdd(key string) bool {
	rp.mutex.Lock()
	defer rp.mutex.Unlock()

	if _, exists := rp.requests[key]; exists {
		return true
	}

	rp.requests[key] = time.Now()

	if len(rp.requests) > rp.maxRequests*2 {
		rp.cleanupLocked()
	}

	return false
}

func (rp *requestsPool) cleanup() {
	rp.mutex.Lock()
	defer rp.mutex.Unlock()
	rp.cleanupLocked()
}

func (rp *requestsPool) cleanupLocked() {
	cutoff := time.Now().Add(-rp.timeout)
	for key, timestamp := range rp.requests {
		if timestamp.Before(cutoff) {
			delete(rp.requests, key)
		}
	}
}
