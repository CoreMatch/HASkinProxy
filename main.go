package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"

	"haskinproxy/config"
	"haskinproxy/internal/cache"
	"haskinproxy/internal/handler"
	"haskinproxy/internal/hrpauth"
	"haskinproxy/internal/router"
	"haskinproxy/internal/service"
)

const configFileName = "config.yaml"

func main() {
	// 1. Load config (auto-generate if missing), located next to the
	// executable (like Armorial Winner Proxy) so it works regardless of CWD.
	cfgPath, err := configPath()
	if err != nil {
		log.Fatalf("locate executable: %v", err)
	}
	if err := config.LoadConfig(cfgPath); err != nil {
		log.Fatalf("Failed to load or generate config: %v", err)
	}

	if id, secret := os.Getenv("HASKINPROXY_CLIENT_ID"), os.Getenv("HASKINPROXY_CLIENT_SECRET"); id != "" || secret != "" {
		if id == "" || secret == "" {
			log.Fatal("HASKINPROXY_CLIENT_ID and HASKINPROXY_CLIENT_SECRET must be supplied together")
		}
		config.AppConfig.Upstream.ClientID, config.AppConfig.Upstream.ClientSecret = id, secret
	}
	// Resolve credentials before NewHAClient captures them.
	resolveUpstreamCredentials(cfgPath)

	// 2. Init components
	haClient := hrpauth.NewHAClient()
	appCache := cache.NewCache()
	cslHandler := handler.NewCSLHandler(haClient, appCache)
	authService := service.NewAuthService(appCache, haClient)
	authHandler := handler.NewAuthHandler(authService)

	// 2.1 Presence handshake with Armorial (bonjour), non-blocking
	if config.AppConfig.Presence.Enabled {
		announcePresence(haClient)
	}

	// 2.2 Upload the compile-time SDK package to Armorial (if configured),
	// non-blocking. The WEBUI SDK handler aggregates it into the frontend
	// build; see MC-Contract sdk-package.md.
	if config.AppConfig.SDK.Enabled {
		uploadSDKPackage(haClient)
	}

	// 3. Setup router
	engine := router.New(cslHandler, authHandler)

	// 4. Start server
	addr := config.AppConfig.Server.ListenAddr
	log.Printf("Armorial Skin Proxy starting on %s", addr)
	if err := engine.Run(addr); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

// configPath returns the config file path next to the executable, so
// the proxy finds its config regardless of the current working
// directory (same approach as WinnerProxy).
func configPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(exe), configFileName), nil
}

// resolveUpstreamCredentials exchanges bootstrap credentials before runtime use.
func resolveUpstreamCredentials(cfgPath string) {
	up := &config.AppConfig.Upstream
	if up.ClientID == "" || up.ClientSecret == "" {
		return // credentials not configured; downstream calls fail as before
	}
	serviceName := config.AppConfig.Presence.Name
	if serviceName == "" {
		serviceName = config.DefaultConfig().Presence.Name
	}
	baseURL := strings.TrimRight(up.BaseURL, "/")
	superID, superSecret := up.ClientID, up.ClientSecret

	scopes := []string{"ops.users.read"}
	if config.AppConfig.SDK.Enabled {
		scopes = append(scopes, "ops.sdk.write")
	}
	res, err := hrpauth.ResolveServiceCredentials(baseURL, serviceName, superID, superSecret, nil, scopes...)
	if err != nil {
		log.Fatalf("credential resolution failed (refusing to start with unverified or super credentials): %v", err)
	}
	if res.Exchanged {
		log.Printf("credentials: super client detected and exchanged for per-service client %q; super credentials discarded from memory", res.ClientID)
		up.ClientID, up.ClientSecret = res.ClientID, res.ClientSecret
		applyResolvedCredentialsToConfigFile(cfgPath, superID, superSecret, res)
	} else {
		log.Printf("credentials: configured client %q confirmed as per-service client (no exchange needed)", up.ClientID)
	}
}

// applyResolvedCredentialsToConfigFile only changes a matching local YAML pair.
func applyResolvedCredentialsToConfigFile(cfgPath, superID, superSecret string, res *hrpauth.Resolution) {
	if config.IsRenderedDeployment() || os.Getenv("HASKINPROXY_CLIENT_SECRET") != "" {
		log.Printf("credentials: replace the deployment bootstrap input with the dedicated %q credential before restarting", res.ClientID)
		return
	}
	n, err := config.RewriteClientCredentials(cfgPath, superID, superSecret, res.ClientID, res.ClientSecret, []string{"upstream"})
	if err != nil {
		log.Printf("ERROR: config file could not be rewritten with the per-service credentials (the service keeps running with the in-memory credentials): %v; inject the dedicated credential before restarting", err)
		return
	}
	log.Printf("credentials: config file rewritten with per-service client %q (sections replaced=%d)", res.ClientID, n)
}

// announcePresence performs the presence (bonjour) handshake with
// Armorial asynchronously. It registers Armorial Skin Proxy in Armorial's
// presence registry, declaring the WEBUI dashboard area it covers, then
// registers the relay rule so the CSL API (/csl/...) is reachable
// through the main service origin. The CustomSkinLoader frontend page is
// delivered separately as a compile-time SDK package (see uploadSDKPackage).
// Failures are only logged as warnings and never block the main process.
func announcePresence(cli *hrpauth.HAClient) {
	cfg := config.AppConfig.Presence
	go func() {
		publicURL := strings.TrimRight(config.AppConfig.Server.PublicURL, "/")

		req := hrpauth.PresenceRequest{
			Name:       cfg.Name,
			TTLSeconds: cfg.TTLSeconds,
			Scope: &hrpauth.PresenceScope{
				Name:          "haskinproxy",
				FrontendAreas: []string{"webui-dash"},
			},
		}
		if err := cli.RegisterPresence(req); err != nil {
			log.Printf("WARN: presence handshake with Armorial failed (proxy continues running): %v", err)
			return
		}
		log.Printf("presence handshake ok: registered as %q", cfg.Name)

		if publicURL == "" {
			return
		}
		if err := cli.RegisterRelay(cfg.Name, []hrpauth.RelayRule{
			// CSL API（Minecraft 客户端）：主服务 origin + /csl/ 前缀，relay 剥离
			// 前缀后转发到本代理根路径（/:username、/textures/:hash）
			{Dest: "/csl", Source: publicURL},
			// Auth 接口（找回密码等）：主服务 origin + /auth -> 本代理 /auth
			{Dest: "/auth", Source: publicURL + "/auth"},
		}); err != nil {
			log.Printf("WARN: relay rule registration with Armorial failed (proxy continues running): %v", err)
			return
		}
		log.Printf("relay rules registered: /csl -> %s", publicURL)
	}()
}
