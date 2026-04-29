package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

type OperatorConfig struct {
	Organization OrganizationConfig    `json:"organization"`
	Language     LanguageConfig        `json:"language"`
	Contact      ContactConfig         `json:"contact"`
	Theme        ThemeConfig           `json:"theme"`
	Pages        map[string]PageConfig `json:"pages"`
}

type OrganizationConfig struct {
	Name                string         `json:"name"`
	OrganizationURL     string         `json:"organizationUrl"`
	OrganizationWebsite string         `json:"organizationWebsite"`
	Email               string         `json:"email"`
	LogoURL             string         `json:"logoUrl"`
	Location            LocationConfig `json:"location"`
	Support             SupportConfig  `json:"support"`
}

type LocationConfig struct {
	LocationID   string `json:"locationId"`
	LocationName string `json:"locationName"`
}

type SupportConfig struct {
	Email   string `json:"email"`
	Website string `json:"website"`
}

type LanguageConfig struct {
	DefaultLanguage  string   `json:"defaultLanguage"`
	DefaultKeyboard  string   `json:"defaultKeyboard"`
	AllowedLanguages []string `json:"allowedLanguages"`
	AllOurLanguages  []string `json:"allOurLanguages"`
}

type ContactConfig struct {
	Email   string `json:"email"`
	Website string `json:"website"`
}

type ThemeConfig struct {
	PrimaryLight         string `json:"primaryLight"`
	PrimaryMedium        string `json:"primaryMedium"`
	PrimaryDark          string `json:"primaryDark"`
	ReturnLight          string `json:"returnLight"`
	ReturnMedium         string `json:"returnMedium"`
	ReservedLight        string `json:"reservedLight"`
	ReservedMedium       string `json:"reservedMedium"`
	InUseLight           string `json:"inUseLight"`
	InUseMedium          string `json:"inUseMedium"`
	SelectionAddedMedium string `json:"selectionAddedMedium"`
}

type PageConfig struct {
	Image string `json:"image"`
}

type LocalState struct {
	ConfigVersion int    `json:"configVersion"`
	LastUpdatedAt string `json:"lastUpdatedAt"`
}

func readConfigVersion(configPath string, statePath string) (int, error) {
	// If the config file does not exist, treat it as version 0.
	// This allows the updater to work on first run.
	_, err := os.Stat(configPath)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}

	// If no config state file exists, treat it as version 0.
	stateFileData, err := os.ReadFile(statePath)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}

	var state LocalState
	if err := json.Unmarshal(stateFileData, &state); err != nil {
		return 0, err
	}

	if state.ConfigVersion < 0 {
		return 0, fmt.Errorf("configVersion must not be negative")
	}

	return state.ConfigVersion, nil
}

func applyConfigUpdate(opts options, response BackendConfigResponse, currentVersion int, identity KioskIdentity) error {
	if response.Config == nil {
		return fmt.Errorf("backend returned an update without config content")
	}

	err := validateConfigResponse(response, currentVersion, identity)
	if err != nil {
		return fmt.Errorf("validate config response: %w", err)
	}

	err = writeJSONAtomically(opts.configPath, response.Config)
	if err != nil {
		return fmt.Errorf("write touchscreen config: %w", err)
	}

	state := LocalState{
		ConfigVersion: response.ConfigVersion,
		LastUpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}

	err = writeJSONAtomically(opts.statePath, state)
	if err != nil {
		return fmt.Errorf("write local state: %w", err)
	}

	fmt.Printf("Updated config to version %d at %s\n", response.ConfigVersion, opts.configPath)
	return nil
}

func validateConfigResponse(response BackendConfigResponse, currentVersion int, identity KioskIdentity) error {
	if response.ConfigVersion <= 0 {
		return fmt.Errorf("missing config version")
	}
	if response.ConfigVersion <= currentVersion {
		return fmt.Errorf("config version %d is not newer than current version %d", response.ConfigVersion, currentVersion)
	}
	if response.ConfigHash == "" {
		return fmt.Errorf("missing config hash")
	}
	if response.Config == nil {
		return fmt.Errorf("missing config content")
	}

	if err := validateOperatorConfig(*response.Config, identity); err != nil {
		return err
	}

	actualHash, err := hashConfig(*response.Config)
	if err != nil {
		return err
	}
	if actualHash != response.ConfigHash {
		return fmt.Errorf("config hash mismatch")
	}

	return nil
}

func validateOperatorConfig(config OperatorConfig, identity KioskIdentity) error {
	if config.Organization.Name == "" {
		return fmt.Errorf("missing organization name")
	}
	if config.Organization.OrganizationURL == "" {
		return fmt.Errorf("missing organization URL")
	}
	if config.Organization.Location.LocationID == "" {
		return fmt.Errorf("missing organization location ID")
	}
	expectedLocationID := strconv.Itoa(identity.LocationCode)
	if config.Organization.Location.LocationID != expectedLocationID {
		return fmt.Errorf("config location ID %q does not match kiosk location code %q", config.Organization.Location.LocationID, expectedLocationID)
	}
	if config.Language.DefaultLanguage == "" {
		return fmt.Errorf("missing default language")
	}
	if len(config.Language.AllowedLanguages) == 0 {
		return fmt.Errorf("missing allowed languages")
	}
	if config.Contact.Email == "" {
		return fmt.Errorf("missing contact email")
	}
	if config.Theme.PrimaryMedium == "" {
		return fmt.Errorf("missing primary theme color")
	}

	requiredPages := []string{
		"home",
		"guest",
		"login",
		"signup",
		"resetPassword",
		"borrowThankyou",
		"returnThankyou",
		"needHelp",
		"ups",
	}

	for _, pageName := range requiredPages {
		page, ok := config.Pages[pageName]
		if !ok {
			return fmt.Errorf("missing page %q", pageName)
		}
		if page.Image == "" {
			return fmt.Errorf("missing image for page %q", pageName)
		}
	}

	return nil
}

func hashConfig(config OperatorConfig) (string, error) {
	data, err := json.Marshal(config)
	if err != nil {
		return "", err
	}

	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func writeJSONAtomically(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmpFile, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()

	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmpFile.Chmod(0644); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}

	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}

	cleanup = false
	if err := syncDirectory(filepath.Dir(path)); err != nil {
		return err
	}

	return nil
}

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()

	return dir.Sync()
}
