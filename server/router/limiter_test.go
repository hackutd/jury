package router

import (
	"sync"
	"testing"
	"time"
)

func TestLimiterBlockedAlwaysRefuses(t *testing.T) {
	limiter := CreateLimiter(10, true)
	for i := range 3 {
		if limiter.CheckNewRequest("1.2.3.4") {
			t.Fatalf("request %d should be refused when Block is true", i)
		}
	}
}

func TestLimiterRateLimitPerIP(t *testing.T) {
	limiter := CreateLimiter(3, false)
	for i := range 3 {
		if !limiter.CheckNewRequest("1.2.3.4") {
			t.Fatalf("request %d from first IP should be allowed", i)
		}
	}
	if limiter.CheckNewRequest("1.2.3.4") {
		t.Fatal("4th request from first IP should be refused")
	}
	if limiter.CheckNewRequest("1.2.3.4") {
		t.Fatal("5th request from first IP should be refused")
	}
	if !limiter.CheckNewRequest("5.6.7.8") {
		t.Fatal("first request from another IP should be independent and allowed")
	}
}

func TestLimiterWindowReset(t *testing.T) {
	limiter := CreateLimiter(1, false)
	if !limiter.CheckNewRequest("1.2.3.4") {
		t.Fatal("first request should be allowed")
	}
	if limiter.CheckNewRequest("1.2.3.4") {
		t.Fatal("second request should be refused before window reset")
	}

	limiter.LastReset = time.Now().Unix() - 61
	if !limiter.CheckNewRequest("1.2.3.4") {
		t.Fatal("request after window reset should be allowed")
	}
	if limiter.IpMap["1.2.3.4"] != 1 {
		t.Fatalf("count after reset = %d, want 1", limiter.IpMap["1.2.3.4"])
	}
}

func TestLimiterMaxZeroRefusesFirstRequest(t *testing.T) {
	limiter := CreateLimiter(0, false)
	if limiter.CheckNewRequest("1.2.3.4") {
		t.Fatal("first request should be refused when MaxReqPerMin is 0")
	}
}

func TestLimiterConcurrentAccess(t *testing.T) {
	limiter := CreateLimiter(100000, false)

	var wg sync.WaitGroup
	for i := range 50 {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			ip := "127.0.0.1"
			if n%2 == 0 {
				ip = "127.0.0.2"
			}
			for range 200 {
				_ = limiter.CheckNewRequest(ip)
			}
		}(i)
	}

	for i := range 10 {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for range 200 {
				limiter.SetMaxReqPerMin(100000)
				limiter.SetBlock(false)
				_ = limiter.CheckNewRequest("127.0.0.3")
			}
		}(i)
	}

	wg.Wait()
}
