// Package util provides the shared plumbing of stepik commands: the Factory
// that builds API clients, error handling and argument helpers.
package util

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"sync"

	"github.com/spf13/pflag"

	"github.com/idfedorov09/stepik-cli/internal/config"
	"github.com/idfedorov09/stepik-cli/internal/oauth"
	"github.com/idfedorov09/stepik-cli/internal/stepik"
)

// Environment variables recognized by the CLI.
const (
	EnvConfigDir    = "STEPIK_CONFIG_DIR"
	EnvClientID     = "STEPIK_CLIENT_ID"
	EnvClientSecret = "STEPIK_CLIENT_SECRET"
	EnvToken        = "STEPIK_TOKEN"
)

// ErrNotLoggedIn is returned by commands that need an authenticated user.
var ErrNotLoggedIn = errors.New("не выполнен вход: запустите `stepik auth login`")

// Factory provides the dependencies of commands. Tests substitute a fake.
type Factory interface {
	// ConfigStore returns the store of persisted settings and tokens.
	ConfigStore() (*config.Store, error)
	// LoadApp returns OAuth application settings, with environment overrides.
	LoadApp() (*config.App, error)
	// Client returns an API client, authenticated if the user is logged in.
	Client() (*stepik.Client, error)
	// AuthenticatedClient returns an authenticated client or ErrNotLoggedIn.
	AuthenticatedClient() (*stepik.Client, error)
	// CurrentUserID returns the id of the logged-in user.
	CurrentUserID(ctx context.Context) (int, error)
}

// ConfigFlags are the global flags that locate configuration.
type ConfigFlags struct {
	ConfigDir string
}

// NewConfigFlags returns ConfigFlags initialized from the environment.
func NewConfigFlags() *ConfigFlags {
	return &ConfigFlags{ConfigDir: os.Getenv(EnvConfigDir)}
}

// AddFlags registers the flags on a flag set.
func (f *ConfigFlags) AddFlags(fs *pflag.FlagSet) {
	fs.StringVar(&f.ConfigDir, "config-dir", f.ConfigDir, "каталог конфигурации (по умолчанию ~/.config/stepik-cli, env "+EnvConfigDir+")")
}

type factoryImpl struct {
	flags *ConfigFlags

	once      sync.Once
	client    *stepik.Client
	clientErr error
	userOnce  sync.Once
	userID    int
	userIDErr error
}

// NewFactory returns the production Factory.
func NewFactory(flags *ConfigFlags) Factory {
	return &factoryImpl{flags: flags}
}

func (f *factoryImpl) ConfigStore() (*config.Store, error) {
	dir := f.flags.ConfigDir
	if dir == "" {
		var err error
		if dir, err = config.DefaultDir(); err != nil {
			return nil, err
		}
	}
	return &config.Store{Dir: dir}, nil
}

func (f *factoryImpl) LoadApp() (*config.App, error) {
	store, err := f.ConfigStore()
	if err != nil {
		return nil, err
	}
	app, err := store.LoadApp()
	if err != nil {
		return nil, err
	}
	if v := os.Getenv(EnvClientID); v != "" {
		app.ClientID = v
	}
	if v := os.Getenv(EnvClientSecret); v != "" {
		app.ClientSecret = v
	}
	return app, nil
}

func (f *factoryImpl) Client() (*stepik.Client, error) {
	f.once.Do(func() { f.client, f.clientErr = f.newClient() })
	return f.client, f.clientErr
}

func (f *factoryImpl) newClient() (*stepik.Client, error) {
	if tok := os.Getenv(EnvToken); tok != "" {
		return stepik.NewClient(stepik.WithTokenSource(oauth.StaticTokenSource(tok))), nil
	}
	store, err := f.ConfigStore()
	if err != nil {
		return nil, err
	}
	token, err := store.LoadToken()
	if errors.Is(err, fs.ErrNotExist) {
		return stepik.NewClient(), nil
	}
	if err != nil {
		return nil, err
	}
	app, err := f.LoadApp()
	if err != nil {
		return nil, err
	}
	oc := &oauth.Client{ClientID: app.ClientID, ClientSecret: app.ClientSecret}
	return stepik.NewClient(stepik.WithTokenSource(oauth.NewTokenSource(oc, token, store))), nil
}

func (f *factoryImpl) AuthenticatedClient() (*stepik.Client, error) {
	c, err := f.Client()
	if err != nil {
		return nil, err
	}
	if !c.Authenticated() {
		return nil, ErrNotLoggedIn
	}
	return c, nil
}

func (f *factoryImpl) CurrentUserID(ctx context.Context) (int, error) {
	f.userOnce.Do(func() {
		c, err := f.AuthenticatedClient()
		if err != nil {
			f.userIDErr = err
			return
		}
		f.userID, f.userIDErr = stepik.CurrentUserID(ctx, c)
	})
	return f.userID, f.userIDErr
}
