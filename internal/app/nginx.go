package app

import (
	"net"

	"davish/internal/nginx"
)

// NginxList returns the sites of sites-available, sites-enabled and
// conf.d, with the certificates of enabled sites.
func (a *App) NginxList(serverID string) ([]nginx.Site, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.nginx.List(a.ctx, serverID)
}

// NginxPlanToggle returns the exact command that turns a site on or off.
func (a *App) NginxPlanToggle(serverID, name string, enable bool) (nginx.TogglePlan, error) {
	if err := a.lock.Check(); err != nil {
		return nginx.TogglePlan{}, err
	}
	return a.nginx.PlanToggle(a.ctx, serverID, name, enable)
}

// NginxToggle runs the confirmed command from NginxPlanToggle.
func (a *App) NginxToggle(serverID, name string, enable bool, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.nginx.Toggle(a.change(), serverID, name, enable, command)
}

// NginxTest runs nginx -t.
func (a *App) NginxTest(serverID string) (nginx.TestResult, error) {
	if err := a.lock.Check(); err != nil {
		return nginx.TestResult{}, err
	}
	return a.nginx.Test(a.ctx, serverID)
}

// NginxReloadCommand is what NginxReload runs, for the confirmation.
func (a *App) NginxReloadCommand() string {
	return nginx.ReloadCommand
}

// NginxReload tests the configuration and reloads nginx if it passes.
func (a *App) NginxReload(serverID string) (nginx.ReloadResult, error) {
	if err := a.lock.Check(); err != nil {
		return nginx.ReloadResult{}, err
	}
	return a.nginx.Reload(a.change(), serverID)
}

// NginxCheckCerts notifies TLS certificates of enabled sites that expire
// within 14 days; nothing happens on a server without nginx.
func (a *App) NginxCheckCerts(serverID string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.nginx.CheckCerts(a.ctx, serverID)
}

// NginxRenewStatus tells whether the server's certificates renew on their own.
func (a *App) NginxRenewStatus(serverID string) (nginx.Renew, error) {
	if err := a.lock.Check(); err != nil {
		return nginx.Renew{}, err
	}
	return a.nginx.RenewStatus(a.ctx, serverID)
}

// NginxPlanRemove describes deleting a site file and the link enabling it,
// with withCerts also the Let's Encrypt certificates only it uses.
func (a *App) NginxPlanRemove(serverID, sitePath string, withCerts bool) (nginx.RemovePlan, error) {
	if err := a.lock.Check(); err != nil {
		return nginx.RemovePlan{}, err
	}
	return a.nginx.PlanRemove(a.ctx, serverID, sitePath, withCerts)
}

// NginxRemove runs the confirmed command of NginxPlanRemove.
func (a *App) NginxRemove(serverID, sitePath string, withCerts bool, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.nginx.Remove(a.change(), serverID, sitePath, withCerts, command)
}

// NginxSiteOptions tells where new sites go and which php-fpm sockets the
// server has.
func (a *App) NginxSiteOptions(serverID string) (nginx.SiteOptions, error) {
	if err := a.lock.Check(); err != nil {
		return nginx.SiteOptions{}, err
	}
	return a.nginx.Options(a.ctx, serverID)
}

// NginxRenderSite returns the config of a new site, for the preview.
func (a *App) NginxRenderSite(site nginx.NewSite) (string, error) {
	return nginx.RenderSite(site)
}

// NginxPlanCreate returns what writing config as a new site runs.
func (a *App) NginxPlanCreate(serverID string, site nginx.NewSite, config string) (nginx.CreatePlan, error) {
	if err := a.lock.Check(); err != nil {
		return nginx.CreatePlan{}, err
	}
	return a.nginx.PlanCreate(a.ctx, serverID, site, config)
}

// NginxCreate runs the confirmed command of NginxPlanCreate.
func (a *App) NginxCreate(serverID string, site nginx.NewSite, config, command string) (nginx.CreateResult, error) {
	if err := a.lock.Check(); err != nil {
		return nginx.CreateResult{}, err
	}
	return a.nginx.Create(a.change(), serverID, site, config, command)
}

// NginxPlanSSL checks the DNS of a site's domains against the server's
// address and returns the certbot command to type into a terminal.
func (a *App) NginxPlanSSL(serverID string, names []string, redirect bool) (nginx.SSLPlan, error) {
	if err := a.lock.Check(); err != nil {
		return nginx.SSLPlan{}, err
	}
	srv, err := a.store.Server(a.ctx, serverID)
	if err != nil {
		return nginx.SSLPlan{}, err
	}
	return nginx.PlanSSL(a.ctx, net.DefaultResolver, srv.Host, names, redirect), nil
}

// NginxPlanEdit describes a quick change to a site; backup repeats an
// earlier plan's backup name, or is empty for a new one.
func (a *App) NginxPlanEdit(serverID, sitePath string, edit nginx.SiteEdit, backup string) (nginx.EditPlan, error) {
	if err := a.lock.Check(); err != nil {
		return nginx.EditPlan{}, err
	}
	return a.nginx.PlanEdit(a.ctx, serverID, sitePath, edit, backup)
}

// NginxEdit runs the confirmed command of NginxPlanEdit.
func (a *App) NginxEdit(serverID, sitePath string, edit nginx.SiteEdit, backup, command string) (nginx.CreateResult, error) {
	if err := a.lock.Check(); err != nil {
		return nginx.CreateResult{}, err
	}
	return a.nginx.Edit(a.change(), serverID, sitePath, edit, backup, command)
}

// NginxContainerList reads the nginx config of a container, for a server
// whose nginx runs in Docker or Podman.
func (a *App) NginxContainerList(serverID, container string) (nginx.ContainerConfig, error) {
	if err := a.lock.Check(); err != nil {
		return nginx.ContainerConfig{}, err
	}
	return a.nginx.ContainerList(a.ctx, serverID, container)
}

// NginxContainerFile returns a file of the container, to show it read-only.
func (a *App) NginxContainerFile(serverID, container, path string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.nginx.ContainerFile(a.ctx, serverID, container, path)
}

// NginxContainerTest runs nginx -t in the container.
func (a *App) NginxContainerTest(serverID, container string) (nginx.TestResult, error) {
	if err := a.lock.Check(); err != nil {
		return nginx.TestResult{}, err
	}
	return a.nginx.ContainerTest(a.ctx, serverID, container)
}

// NginxContainerReload runs the confirmed command of NginxContainerList's
// Reload: nginx -t, then a reload if it passes, in the container.
func (a *App) NginxContainerReload(serverID, container, command string) (nginx.ReloadResult, error) {
	if err := a.lock.Check(); err != nil {
		return nginx.ReloadResult{}, err
	}
	return a.nginx.ContainerReload(a.change(), serverID, container, command)
}

// WebKinds returns the web servers configured on the server: nginx,
// apache, caddy, litespeed.
func (a *App) WebKinds(serverID string) ([]string, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.nginx.Kinds(a.ctx, serverID)
}

// ApacheList returns Apache's sites, read only.
func (a *App) ApacheList(serverID string) ([]nginx.Site, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.nginx.ListApache(a.ctx, serverID)
}

// CaddyList returns the site blocks of the Caddyfile and its imports, read
// only.
func (a *App) CaddyList(serverID string) ([]nginx.Site, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.nginx.ListCaddy(a.ctx, serverID)
}

// LiteSpeedList returns OpenLiteSpeed's virtual hosts, read only.
func (a *App) LiteSpeedList(serverID string) ([]nginx.Site, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.nginx.ListLiteSpeed(a.ctx, serverID)
}

// WebPlanToggle returns the exact command that turns a site of kind on or
// off: nginx, or Apache on Debian and Ubuntu.
func (a *App) WebPlanToggle(serverID, kind, name string, enable bool) (nginx.TogglePlan, error) {
	if err := a.lock.Check(); err != nil {
		return nginx.TogglePlan{}, err
	}
	return a.nginx.WebPlanToggle(a.ctx, serverID, kind, name, enable)
}

// WebToggle runs the confirmed command from WebPlanToggle.
func (a *App) WebToggle(serverID, kind, name string, enable bool, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.nginx.WebToggle(a.change(), serverID, kind, name, enable, command)
}

// WebTest tests the config of Apache or Caddy.
func (a *App) WebTest(serverID, kind string) (nginx.TestResult, error) {
	if err := a.lock.Check(); err != nil {
		return nginx.TestResult{}, err
	}
	return a.nginx.WebTest(a.ctx, serverID, kind)
}

// WebReloadCommand is what WebReload runs for Apache or Caddy, for the
// confirmation.
func (a *App) WebReloadCommand(serverID, kind string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.nginx.WebReloadCommand(a.ctx, serverID, kind)
}

// WebReload runs the confirmed command from WebReloadCommand.
func (a *App) WebReload(serverID, kind, command string) (nginx.ReloadResult, error) {
	if err := a.lock.Check(); err != nil {
		return nginx.ReloadResult{}, err
	}
	return a.nginx.WebReload(a.change(), serverID, kind, command)
}
