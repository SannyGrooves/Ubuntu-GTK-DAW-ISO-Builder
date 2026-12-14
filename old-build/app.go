package main

import (
	"context"
	"errors"
	"sync"

	"isobuilder/internal/host"
	"isobuilder/internal/hostselect"
	"isobuilder/internal/preflight"
	"isobuilder/internal/version"
)

// App is bound to the frontend. Every exported method is callable from JavaScript as
// window.go.main.App.<Method>. Methods return plain data; errors become rejected promises.
type App struct {
	ctx context.Context

	mu     sync.Mutex
	distro string
	host   host.Adapter
}

// NewApp creates the app.
func NewApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

// AppInfo is shown in the About box.
type AppInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Commit  string `json:"commit"`
}

// Info returns the app name and version.
func (a *App) Info() AppInfo {
	return AppInfo{Name: version.AppName, Version: version.Version, Commit: version.Commit}
}

// PreflightResult is the preflight report or the guidance to set up the build environment.
type PreflightResult struct {
	Report   *preflight.Report `json:"report,omitempty"`
	Guidance string            `json:"guidance,omitempty"`
}

// SetDistro chooses the WSL2 distro used on Windows. Empty means the default distro.
func (a *App) SetDistro(name string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.distro, a.host = name, nil
}

// Preflight checks the build environment.
func (a *App) Preflight() (PreflightResult, error) {
	h, err := a.adapter()
	if err != nil {
		var g *hostselect.GuidanceError
		if errors.As(err, &g) {
			return PreflightResult{Guidance: g.Error()}, nil
		}
		return PreflightResult{}, err
	}
	rep := preflight.Run(a.context(), h, preflight.Defaults())
	return PreflightResult{Report: &rep}, nil
}

func (a *App) adapter() (host.Adapter, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.host != nil {
		return a.host, nil
	}
	h, err := hostselect.Select(a.context(), hostselect.Options{Distro: a.distro})
	if err != nil {
		return nil, err
	}
	a.host = h
	return h, nil
}

func (a *App) context() context.Context {
	if a.ctx == nil {
		return context.Background()
	}
	return a.ctx
}
