package main

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestTabLifecycle(t *testing.T) {
	life := newTabLifecycle(time.Second, 180*time.Millisecond)
	defer life.stop()
	server := httptest.NewServer(http.HandlerFunc(life.serve))
	defer server.Close()
	open := func() *http.Response {
		t.Helper()
		response, err := http.Get(server.URL)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != 200 || response.Header.Get("Content-Type") != "text/event-stream" {
			t.Fatal("invalid presence response")
		}
		line, err := bufio.NewReader(response.Body).ReadString('\n')
		if err != nil || line != "retry: 1000\n" {
			t.Fatal("presence stream not established", line, err)
		}
		return response
	}
	a := open()
	b := open()
	a.Body.Close()
	select {
	case <-life.done:
		t.Fatal("closed while another tab is connected")
	case <-time.After(250 * time.Millisecond):
	}
	b.Body.Close()
	// Navigate/reload: a new document opens within the grace period.
	time.Sleep(40 * time.Millisecond)
	c := open()
	select {
	case <-life.done:
		t.Fatal("closed during navigation")
	case <-time.After(250 * time.Millisecond):
	}
	c.Body.Close()
	select {
	case <-life.done:
	case <-time.After(2 * time.Second):
		t.Fatal("did not close after last tab")
	}
}

func TestStartupTimeout(t *testing.T) {
	life := newTabLifecycle(30*time.Millisecond, time.Second)
	defer life.stop()
	select {
	case <-life.done:
	case <-time.After(time.Second):
		t.Fatal("startup timeout not applied")
	}
	if life.attach() {
		t.Fatal("accepted tab after shutdown")
	}
}
