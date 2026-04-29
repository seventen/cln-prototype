package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

type BackendUpdatesResponse struct {
	StatusCode int
	Updates    BackendUpdates `json:"updates"`
}

type BackendUpdates struct {
	Config BackendUpdateVersion `json:"config"`
}

type BackendUpdateVersion struct {
	LatestVersion int `json:"latestVersion"`
}

type BackendConfigResponse struct {
	StatusCode    int
	ConfigVersion int             `json:"configVersion"`
	ConfigHash    string          `json:"configHash"`
	Config        *OperatorConfig `json:"config,omitempty"`
}

// Default latest config version returned by the backend stub.
const defaultBackendStubConfigVersion = 18

func buildBackendRequest(endpoint string, sessionJWT string) (*http.Request, error) {
	if endpoint == "" {
		return nil, fmt.Errorf("missing backend endpoint")
	}
	if sessionJWT == "" {
		return nil, fmt.Errorf("missing session JWT")
	}

	request, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}

	request.Header.Set("Authorization", "Bearer "+sessionJWT)
	request.Header.Set("Accept", "application/json")

	return request, nil
}

func callBackendUpdates(request *http.Request, latestVersion int) (BackendUpdatesResponse, error) {
	// A production implementation would execute the prepared HTTPS request here
	// and decode the backend response. The prototype returns a stubbed response.
	return stubBackendUpdatesResponse(request, latestVersion)
}

func callBackendConfig(request *http.Request, identity KioskIdentity, latestVersion int) (BackendConfigResponse, error) {
	// A production implementation would execute the prepared HTTPS request here
	// and decode the backend response. The prototype returns a stubbed response.
	return stubBackendConfigResponse(request, identity, latestVersion)
}

func stubBackendUpdatesResponse(request *http.Request, latestVersion int) (BackendUpdatesResponse, error) {
	if latestVersion <= 0 {
		return BackendUpdatesResponse{}, fmt.Errorf("stub latest version must be positive")
	}
	if err := validateBackendRequest(request); err != nil {
		return BackendUpdatesResponse{}, err
	}

	return BackendUpdatesResponse{
		StatusCode: http.StatusOK,
		Updates: BackendUpdates{
			Config: BackendUpdateVersion{
				LatestVersion: latestVersion,
			},
		},
	}, nil
}

func stubBackendConfigResponse(request *http.Request, identity KioskIdentity, latestVersion int) (BackendConfigResponse, error) {
	if latestVersion <= 0 {
		return BackendConfigResponse{}, fmt.Errorf("stub latest version must be positive")
	}

	if err := validateBackendRequest(request); err != nil {
		return BackendConfigResponse{}, err
	}

	config := mockedOperatorConfig(identity)

	configHash, err := hashConfigForBackendStub(config)
	if err != nil {
		return BackendConfigResponse{}, err
	}

	return BackendConfigResponse{
		StatusCode:    http.StatusOK,
		ConfigVersion: latestVersion,
		ConfigHash:    configHash,
		Config:        &config,
	}, nil
}

func validateBackendRequest(request *http.Request) error {
	if request == nil {
		return fmt.Errorf("missing backend request")
	}
	if request.Method != http.MethodGet {
		return fmt.Errorf("unexpected backend request method %q", request.Method)
	}
	if request.Header.Get("Accept") != "application/json" {
		return fmt.Errorf("missing Accept: application/json header")
	}
	authHeader := request.Header.Get("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") || strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer ")) == "" {
		return fmt.Errorf("missing Authorization bearer header")
	}

	return nil
}

func hashConfigForBackendStub(config OperatorConfig) (string, error) {
	configData, err := json.Marshal(config)
	if err != nil {
		return "", err
	}

	sum := sha256.Sum256(configData)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func mockedOperatorConfig(identity KioskIdentity) OperatorConfig {
	return OperatorConfig{
		Organization: OrganizationConfig{
			Name:                "Example Library",
			OrganizationURL:     identity.KioskURL,
			OrganizationWebsite: "example.myturn.com",
			Email:               "contact@example.com",
			LogoURL:             "https://example.myturn.com/logo.png",
			Location: LocationConfig{
				LocationID:   fmt.Sprintf("%d", identity.LocationCode),
				LocationName: "Main Library",
			},
			Support: SupportConfig{
				Email:   "support@example.com",
				Website: "example.myturn.com",
			},
		},
		Language: LanguageConfig{
			DefaultLanguage: "en",
			DefaultKeyboard: "en",
			AllowedLanguages: []string{
				"en",
				"is",
			},
			AllOurLanguages: []string{
				"sv",
				"en",
				"fr",
				"de",
				"is",
				"pl",
				"pt",
				"es",
				"no",
				"da",
				"nl-BE",
			},
		},
		Contact: ContactConfig{
			Email:   "support@example.com",
			Website: "example.myturn.com",
		},
		Theme: ThemeConfig{
			PrimaryLight:         "#BEDCCA",
			PrimaryMedium:        "#009E77",
			PrimaryDark:          "#28544E",
			ReturnLight:          "#F9DEC1",
			ReturnMedium:         "#E69944",
			ReservedLight:        "#C9E1FF",
			ReservedMedium:       "#97ADFF",
			InUseLight:           "#DEDEDE",
			InUseMedium:          "#BDBDBD",
			SelectionAddedMedium: "#B987F7",
		},
		Pages: map[string]PageConfig{
			"home":           {Image: "https://example.myturn.com/images/home.jpg"},
			"guest":          {Image: "https://example.myturn.com/images/guest.jpg"},
			"login":          {Image: "https://example.myturn.com/images/login.jpg"},
			"signup":         {Image: "https://example.myturn.com/images/signup.jpg"},
			"resetPassword":  {Image: "https://example.myturn.com/images/reset-password.jpg"},
			"borrowThankyou": {Image: "https://example.myturn.com/images/borrow-thankyou.jpg"},
			"returnThankyou": {Image: "https://example.myturn.com/images/return-thankyou.jpg"},
			"needHelp":       {Image: "https://example.myturn.com/images/need-help.jpg"},
			"ups":            {Image: "https://example.myturn.com/images/ups.jpg"},
		},
	}
}
