// Copyright 2026 Arduino SA
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/googollee/go-socket.io/engineio"
	"github.com/googollee/go-socket.io/engineio/transport"
	"github.com/googollee/go-socket.io/engineio/transport/websocket"
	"github.com/stretchr/testify/require"
)

// The agent is contacted by web pages served from other origins: the websocket
// transport must not enforce the same-origin policy.
func TestWebsocketCrossOriginConnection(t *testing.T) {
	r := gin.New()
	r.GET("/socket.io/", wsHandler().ServeHTTP)
	ts := httptest.NewServer(r)
	defer ts.Close()

	dialer := engineio.Dialer{Transports: []transport.Transport{websocket.Default}}
	conn, err := dialer.Dial(ts.URL+"/socket.io/?EIO=3", http.Header{
		"Origin": []string{"https://create.arduino.cc"},
	})
	require.NoError(t, err)

	// The hub is not running during the tests, so we take its place here.
	receive := func(ch chan *connection) *connection {
		select {
		case c := <-ch:
			return c
		case <-time.After(5 * time.Second):
			require.FailNow(t, "timeout waiting for the connection event")
			return nil
		}
	}
	registered := receive(h.register)
	// Close may report an error if the server drops the connection first: what matters
	// is that the connection gets unregistered.
	_ = conn.Close()
	require.Same(t, registered, receive(h.unregister))
	close(registered.send)
}
