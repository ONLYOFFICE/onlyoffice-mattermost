/**
 *
 * (c) Copyright Ascensio System SIA 2026
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 */
package cmd

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	jwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/v8/platform/shared/filestore"
	"github.com/pkg/errors"
	"go.uber.org/fx"

	integration "github.com/ONLYOFFICE/onlyoffice-mattermost"
	"github.com/ONLYOFFICE/onlyoffice-mattermost/public"
	"github.com/ONLYOFFICE/onlyoffice-mattermost/server/pkg/bot"
	"github.com/ONLYOFFICE/onlyoffice-mattermost/server/pkg/callback"
	"github.com/ONLYOFFICE/onlyoffice-mattermost/server/pkg/client"
	"github.com/ONLYOFFICE/onlyoffice-mattermost/server/pkg/common"
	"github.com/ONLYOFFICE/onlyoffice-mattermost/server/pkg/configuration"
	"github.com/ONLYOFFICE/onlyoffice-mattermost/server/pkg/converter"
	"github.com/ONLYOFFICE/onlyoffice-mattermost/server/pkg/crypto"
	"github.com/ONLYOFFICE/onlyoffice-mattermost/server/pkg/file"
	"github.com/ONLYOFFICE/onlyoffice-mattermost/server/pkg/health"
	"github.com/ONLYOFFICE/onlyoffice-mattermost/server/web"
	"github.com/ONLYOFFICE/onlyoffice-mattermost/server/web/controller"
	"github.com/ONLYOFFICE/onlyoffice-mattermost/server/web/middleware"
)

var (
	PluginID      = integration.Manifest.Id
	PluginVersion = integration.Manifest.Version
)

type Plugin struct {
	plugin.MattermostPlugin
	snapshot *snapshot

	app               *fx.App
	configuration     *configuration.Configuration
	configurationLock sync.RWMutex

	router        *mux.Router
	healthChecker health.Checker
	commandClient client.CommandClient
	jwtManager    crypto.JwtManager

	ready bool
}

func (p *Plugin) handleConfigError(config *configuration.Configuration, err error, message string) error {
	config.Error = err
	logMessage := common.OnlyofficeLoggerCmdPrefix + message
	if err != nil {
		logMessage += ": " + err.Error()
	}

	p.logError(logMessage)
	p.setConfiguration(config)

	time.AfterFunc(100*time.Millisecond, func() {
		if p.API != nil {
			if disableErr := p.API.DisablePlugin(PluginID); disableErr != nil {
				p.API.LogError(
					common.OnlyofficeLoggerCmdPrefix + "Could not disable the plugin via Mattermost API: " + disableErr.Message,
				)
			}
		}
	})

	return err
}

func (p *Plugin) logError(message string) {
	if p.API != nil {
		p.API.LogError(message)
	} else {
		fmt.Println(message)
	}
}

func (p *Plugin) provideFormatManager() public.FormatManager {
	formatManager, err := public.NewMapFormatManager()
	if err != nil {
		panic(err)
	}

	return formatManager
}

func (p *Plugin) provideFileBackend() filestore.FileBackend {
	serverConfig := p.API.GetUnsanitizedConfig()
	if serverConfig == nil {
		p.logError(common.OnlyofficeLoggerCmdPrefix + "Failed to initialize file backend: could not get server configuration")
		return nil
	}

	fileSettings := &serverConfig.FileSettings
	fileSettings.AmazonS3SSL = model.NewPointer(model.SafeDereference(fileSettings.AmazonS3SSL))
	fileSettings.AzureSSL = model.NewPointer(model.SafeDereference(fileSettings.AzureSSL))
	fileSettings.SetDefaults(true)

	license := p.API.GetLicense()
	compliance := license != nil && license.Features != nil && model.SafeDereference(license.Features.Compliance)

	fs, err := filestore.NewFileBackend(
		filestore.NewFileBackendSettingsFromConfig(
			&serverConfig.FileSettings,
			compliance,
			model.SafeDereference(serverConfig.ServiceSettings.EnableInsecureOutgoingConnections),
			model.SafeDereference(serverConfig.ServiceSettings.AllowedUntrustedInternalConnections),
		),
	)

	if err != nil {
		p.logError(common.OnlyofficeLoggerCmdPrefix + "Failed to initialize file backend: " + err.Error())
		return nil
	}

	return fs
}

func (p *Plugin) initializeContainer() *fx.App {
	return fx.New(
		fx.NopLogger,
		fx.Supply(p),
		fx.Provide(
			func() plugin.API { return p.API },
			func() *configuration.Configuration { return p.configuration },
			func() middleware.AuthorizationMiddleware {
				return middleware.NewAuthorizationMiddleware(p.API)
			},
			p.provideFormatManager,
			p.provideFileBackend,
			controller.NewCreateHandler,
			controller.NewConvertHandler,
			controller.NewEditorHandler,
			controller.NewCallbackHandler,
			controller.NewPermissionsHandler,
			controller.NewDownloadHandler,
			controller.NewCodeHandler,
			controller.NewNotFoundHandler,
			controller.NewMentionsHandler,
			controller.NewHealthHandler,
			fx.Annotate(
				func() string {
					botID, err := p.EnsureBot()
					if err != nil {
						panic(err)
					}
					return botID
				},
				fx.ResultTags(`name:"bot_id"`),
			),
		),
		file.Module,
		callback.Module,
		crypto.Module,
		client.Module,
		converter.Module,
		bot.Module,
		health.Module,
		web.Module,
		fx.Invoke(func(router *mux.Router) { p.router = router }),
		fx.Invoke(func(commandClient client.CommandClient) { p.commandClient = commandClient }),
		fx.Invoke(func(jwtManager crypto.JwtManager) { p.jwtManager = jwtManager }),
		fx.Invoke(func(healthChecker health.Checker) { p.healthChecker = healthChecker }),
	)
}

func (p *Plugin) SetAPI(api plugin.API) {
	p.MattermostPlugin.SetAPI(api)
	p.snapshot = newSnapshot(api)
}

func (p *Plugin) OnActivate() error {
	if p.configuration == nil {
		return errors.New("plugin configuration is not initialized")
	}

	if p.configuration.Error != nil {
		return p.configuration.Error
	}

	if p.healthChecker != nil {
		p.healthChecker.Start()
	}

	return nil
}

func (p *Plugin) OnDeactivate() error {
	if p.healthChecker != nil {
		p.healthChecker.Stop()
	}

	if p.app != nil {
		return p.app.Stop(context.Background())
	}

	return nil
}

func (p *Plugin) OnConfigurationChange() error {
	defer func() {
		if r := recover(); r != nil {
			message := common.OnlyofficeLoggerCmdPrefix + fmt.Sprintf("Panic in OnConfigurationChange: %v", r)
			p.logError(message)
			time.AfterFunc(100*time.Millisecond, func() {
				if p.API != nil {
					if disableErr := p.API.DisablePlugin(PluginID); disableErr != nil {
						p.API.LogError(
							common.OnlyofficeLoggerCmdPrefix +
								"Could not disable the plugin via Mattermost API: " +
								disableErr.Message,
						)
					}
				}
			})
		}
	}()

	previousFormats := ""
	previousOwnerProtected := false
	previousPluginsEnabled := true
	previousMacrosEnabled := true
	previousOpenEditorOnClick := false
	previousOpenEditorInNewTab := false
	if p.configuration != nil {
		previousFormats = p.configuration.Formats
		previousOwnerProtected = p.configuration.OwnerProtected
		previousPluginsEnabled = p.configuration.PluginsEnabled
		previousMacrosEnabled = p.configuration.MacrosEnabled
		previousOpenEditorOnClick = p.configuration.OpenEditorOnClick
		previousOpenEditorInNewTab = p.configuration.OpenEditorInNewTab
	}

	p.snapshot.reconcileSnapshot()

	configuration, err := p.prepareConfiguration()
	if err != nil {
		return err
	}

	p.setConfiguration(configuration)
	if reinitErr := p.reinitializeContainer(configuration); reinitErr != nil {
		return nil
	}

	err = p.validateConfiguration()
	if err != nil {
		return err
	}

	if previousFormats != configuration.Formats ||
		previousOwnerProtected != configuration.OwnerProtected ||
		previousPluginsEnabled != configuration.PluginsEnabled ||
		previousMacrosEnabled != configuration.MacrosEnabled ||
		previousOpenEditorOnClick != configuration.OpenEditorOnClick ||
		previousOpenEditorInNewTab != configuration.OpenEditorInNewTab {
		p.publishConfigChange()
	}

	return nil
}

func (p *Plugin) ConfigurationWillBeSaved(newConfig *model.Config) (*model.Config, error) {
	if newConfig == nil || p.API == nil {
		return nil, nil
	}

	currentSettings := p.snapshot.restoredSettings()
	if len(currentSettings) == 0 {
		return nil, nil
	}

	if newConfig.PluginSettings.Plugins == nil {
		newConfig.PluginSettings.Plugins = make(map[string]map[string]any)
	}

	newSettings := newConfig.PluginSettings.Plugins[PluginID]
	if newSettings == nil {
		newSettings = make(map[string]any)
	}

	restored := make([]string, 0)
	for key, value := range currentSettings {
		if _, exists := newSettings[key]; !exists {
			newSettings[key] = value
			restored = append(restored, key)
		}
	}

	if len(restored) == 0 {
		return nil, nil
	}

	newConfig.PluginSettings.Plugins[PluginID] = newSettings
	p.API.LogWarn(
		common.OnlyofficeLoggerCmdPrefix+"Restored plugin settings missing from the saved configuration",
		"settings", strings.Join(restored, ", "),
	)

	return newConfig, nil
}

func (p *Plugin) reinitializeContainer(config *configuration.Configuration) error {
	if p.healthChecker != nil {
		p.healthChecker.Stop()
	}

	if p.app != nil {
		tctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := p.app.Stop(tctx); err != nil {
			p.logError(common.OnlyofficeLoggerCmdPrefix + "Failed to stop existing fx container: " + err.Error())
			return err
		}
		p.app = nil
		p.commandClient = nil
		p.jwtManager = nil
		p.healthChecker = nil
		p.ready = false
	}

	p.app = p.initializeContainer()
	if p.app == nil {
		err := fmt.Errorf("failed to initialize fx container")
		_ = p.handleConfigError(config, err, "Failed to initialize plugin dependencies")
		return err
	}

	tctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := p.app.Start(tctx); err != nil {
		_ = p.handleConfigError(config, err, "Failed to start plugin dependencies")
		return err
	}

	if p.healthChecker != nil {
		p.healthChecker.Start()
	}

	p.ready = true
	return nil
}

func (p *Plugin) prepareConfiguration() (*configuration.Configuration, error) {
	config := new(configuration.Configuration)
	if err := p.API.LoadPluginConfiguration(config); err != nil {
		return nil, errors.Wrap(err, "failed to load plugin configuration")
	}

	p.snapshot.applySnapshot(config)
	if dropped := config.SanitizeConfiguration(); len(dropped) > 0 {
		p.API.LogWarn(
			common.OnlyofficeLoggerCmdPrefix+"Ignoring unknown formats in the configuration",
			"formats", strings.Join(dropped, ", "),
		)
	}

	config.HandleDemoConfiguration(p.API)
	return config, nil
}

func (p *Plugin) validateConfiguration() error {
	config, err := p.prepareConfiguration()
	if err != nil {
		return err
	}

	if err := config.IsValid(); err != nil {
		return p.handleConfigError(config, err, "Configuration validation failed")
	}

	if err := p.validateDependencies(config); err != nil {
		return err
	}

	if err := p.validateDocumentServer(config); err != nil {
		return err
	}

	p.setConfiguration(config)
	p.API.LogInfo(common.OnlyofficeLoggerCmdPrefix + "Configuration updated successfully")
	return nil
}

func (p *Plugin) validateDependencies(config *configuration.Configuration) error {
	if p.commandClient == nil {
		err := fmt.Errorf("command client is nil after container initialization")
		return p.handleConfigError(config, err, "Plugin dependency initialization failed")
	}

	if p.jwtManager == nil {
		err := fmt.Errorf("jwt manager is nil after container initialization")
		return p.handleConfigError(config, err, "Plugin dependency initialization failed")
	}

	return nil
}

func (p *Plugin) validateDocumentServer(config *configuration.Configuration) error {
	token, err := p.createVersionToken(config)
	if err != nil {
		return p.handleConfigError(config, err, "Could not sign a JWT")
	}

	resp, err := p.sendVersionRequest(config, token)
	if err != nil {
		if client.IsBlockedDestination(err) {
			return p.handleConfigError(
				config,
				&common.InvalidDocumentServerAddressError{Reason: "invalid Document Server address"},
				"Configuration validation failed",
			)
		}

		return p.handleConfigError(config, err, "Could not reach document server")
	}

	if resp.Error != 0 {
		err := &common.DocumentServerCommandResponseError{Code: resp.Error}
		return p.handleConfigError(
			config,
			err,
			"Could not retrieve document server version, please check your credentials and make sure that document server version is 8.2 or higher",
		)
	}

	return p.validateServerVersion(config, resp.Version)
}

func (p *Plugin) createVersionToken(config *configuration.Configuration) (string, error) {
	vreq := client.VersionRequest{Command: "version"}
	vreq.IssuedAt = jwt.NewNumericDate(time.Now())
	vreq.ExpiresAt = jwt.NewNumericDate(time.Now().Add(1 * time.Minute))
	return p.jwtManager.Sign([]byte(config.DESJwt), vreq)
}

func (p *Plugin) sendVersionRequest(config *configuration.Configuration, token string) (client.VersionResponse, error) {
	resp, err := p.commandClient.SendVersion(
		config.DESAddress+client.OnlyofficeCommandServicePath+"?shardkey="+uuid.New().String(),
		client.VersionRequest{
			Command: "version",
			Token:   token,
		},
		4*time.Second,
	)

	return resp, err
}

func (p *Plugin) validateServerVersion(config *configuration.Configuration, versionStr string) error {
	if versionStr == "" || len(versionStr) == 0 {
		p.logError(common.OnlyofficeLoggerCmdPrefix + "Received empty version from document server")
		return p.handleConfigError(
			config,
			common.ErrParseDocumentServerVersion,
			"Could not parse document server version, please check your credentials and make sure that document server version is 8.2 or higher",
		)
	}

	parts := strings.SplitN(strings.TrimSpace(versionStr), ".", 3)
	major, err := strconv.Atoi(parts[0])
	minor := 0
	if err == nil && len(parts) > 1 {
		minor, err = strconv.Atoi(parts[1])
	}

	if err != nil {
		return p.handleConfigError(
			config,
			common.ErrParseDocumentServerVersion,
			"Could not parse document server version, please check your credentials and make sure that document server version is 8.2 or higher",
		)
	}

	if major < 8 || (major == 8 && minor < 2) {
		return p.handleConfigError(
			config,
			common.ErrDeprecatedDocumentServerVersion,
			"Document server version is deprecated, please update your document server to version 8.2 or higher",
		)
	}

	return nil
}

func (p *Plugin) EnsureBot() (string, error) {
	bot := &model.Bot{
		Username:    "onlyoffice",
		DisplayName: "ONLYOFFICE",
		Description: "ONLYOFFICE Helper",
	}

	botID, err := p.API.EnsureBotUser(bot)
	if err != nil {
		return "", common.ErrCreateBotProfile
	}

	bundlePath, err := p.API.GetBundlePath()
	if err != nil {
		return "", err
	}

	profileImage, err := os.ReadFile(filepath.Join(bundlePath, "assets", "logo.png"))
	if err != nil {
		return "", common.ErrLoadBotProfileImage
	}

	if appErr := p.API.SetProfileImage(botID, profileImage); appErr != nil {
		return "", common.ErrSetBotProfileImage
	}

	return botID, nil
}

func (p *Plugin) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
	if p.router == nil {
		p.API.LogError("Router not initialized")
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	p.router.ServeHTTP(w, r)
}

func (p *Plugin) getConfiguration() *configuration.Configuration {
	p.configurationLock.RLock()
	defer p.configurationLock.RUnlock()

	if p.configuration == nil {
		return &configuration.Configuration{}
	}

	return p.configuration
}

func (p *Plugin) setConfiguration(configuration *configuration.Configuration) {
	p.configurationLock.Lock()
	defer p.configurationLock.Unlock()

	if configuration != nil && p.configuration == configuration {
		// Ignore assignment if the configuration struct is empty. Go will optimize the
		// allocation for same to point at the same memory address, breaking the check
		// above.
		if reflect.ValueOf(*configuration).NumField() == 0 {
			return
		}

		panic("setConfiguration called with the existing configuration")
	}

	configuration.SanitizeConfiguration()
	configuration.HandleDemoConfiguration(p.API)
	p.configuration = configuration
}

func (p *Plugin) publishConfigChange() {
	if p.API == nil {
		return
	}

	event := map[string]any{
		"config_updated": true,
	}

	p.API.PublishWebSocketEvent(
		"config_changed",
		event,
		&model.WebsocketBroadcast{},
	)

	p.API.LogDebug(common.OnlyofficeLoggerCmdPrefix + "Published config change event")
}
