package support

import (
	"errors"
	"reflect"
	"time"
	"unsafe"

	gofiber "github.com/gofiber/fiber/v3"
	goravelfiber "github.com/goravel/fiber"
	"github.com/goravel/framework/contracts/route"
	"github.com/goravel/framework/facades"
	frameworkroute "github.com/goravel/framework/route"
)

// ServerTimeouts are the connection deadlines of the HTTP server.
type ServerTimeouts struct {
	// Read is the time a client has to send the request line, headers and
	// body: a slow client (slowloris) cannot hold a connection open longer.
	Read time.Duration
	// Idle is how long a keep-alive connection waits for the next request;
	// it also bounds how long shutdown waits for idle connections.
	Idle time.Duration
	// Write bounds sending one response; 0 (the default) leaves it open, so
	// large downloads (backups, exports) on slow links are not cut off.
	Write time.Duration
}

// ConfiguredServerTimeouts reads http.timeouts (HTTP_READ_TIMEOUT,
// HTTP_IDLE_TIMEOUT, HTTP_WRITE_TIMEOUT, in seconds).
func ConfiguredServerTimeouts() ServerTimeouts {
	config := facades.Config()

	return ServerTimeouts{
		Read:  time.Duration(config.GetInt("http.timeouts.read", 60)) * time.Second,
		Idle:  time.Duration(config.GetInt("http.timeouts.idle", 120)) * time.Second,
		Write: time.Duration(config.GetInt("http.timeouts.write", 0)) * time.Second,
	}
}

// ApplyServerTimeouts sets the deadlines on the Fiber server. goravel/fiber
// builds its fiber.Config without any and keeps the app unexported, so the
// app is reached by reflection; the underlying fasthttp server reads these
// fields when it starts serving, so this must run before Route().Run().
// A newer goravel/fiber that renames the field fails here (and in the
// tests) instead of silently serving without deadlines.
func ApplyServerTimeouts(router route.Route, timeouts ServerTimeouts) error {
	app, err := fiberApp(router)
	if err != nil {
		return err
	}
	server := app.Server()
	server.ReadTimeout = timeouts.Read
	server.IdleTimeout = timeouts.Idle
	server.WriteTimeout = timeouts.Write

	return nil
}

// FiberServerTimeouts reports the deadlines currently set (tests).
func FiberServerTimeouts(router route.Route) (ServerTimeouts, error) {
	app, err := fiberApp(router)
	if err != nil {
		return ServerTimeouts{}, err
	}
	server := app.Server()

	return ServerTimeouts{Read: server.ReadTimeout, Idle: server.IdleTimeout, Write: server.WriteTimeout}, nil
}

func fiberApp(router route.Route) (*gofiber.App, error) {
	// The facade wraps the driver (framework route.Route embeds it).
	if wrapper, ok := router.(*frameworkroute.Route); ok {
		router = wrapper.Route
	}
	fiberRoute, ok := router.(*goravelfiber.Route)
	if !ok {
		return nil, errors.New("server timeouts: the route is not goravel/fiber")
	}
	field := reflect.ValueOf(fiberRoute).Elem().FieldByName("instance")
	if !field.IsValid() || field.Type() != reflect.TypeOf((*gofiber.App)(nil)) {
		return nil, errors.New("server timeouts: goravel/fiber has no *fiber.App field \"instance\"")
	}
	app, _ := reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().Interface().(*gofiber.App)
	if app == nil || app.Server() == nil {
		return nil, errors.New("server timeouts: the fiber app is not built yet")
	}

	return app, nil
}
