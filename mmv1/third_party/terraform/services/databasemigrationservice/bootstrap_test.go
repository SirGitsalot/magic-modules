// Copyright IBM Corp. 2014, 2026
// SPDX-License-Identifier: MPL-2.0
package databasemigrationservice_test

import (
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/databasemigrationservice"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

const (
	bootstrapDMSConversionWorkspacePrefix   = "tf-boot-dms-cw-"
	bootstrapDMSConversionWorkspaceLocation = "us-central1"
	bootstrapDMSConversionWorkspaceWait     = 10 * time.Minute
)

var (
	bootstrapDMSConversionWorkspaceMu    sync.Mutex
	bootstrapDMSConversionWorkspaceCache = make(map[string]string)
)

func bootstrapDMSConversionWorkspaceID() string {
	suffix := strings.Replace(envvar.GetTestProjectFromEnv(), "ci-test-project-", "", 1)
	id := bootstrapDMSConversionWorkspacePrefix + suffix
	if len(id) > 63 {
		id = strings.TrimRight(id[:63], "-")
	}
	return id
}

// BootstrapConversionWorkspace returns the ID of a persistent conversion
// workspace in us-central1, creating it on first use if it does not exist.
func BootstrapConversionWorkspace(t *testing.T) string {
	t.Helper()

	cwID := bootstrapDMSConversionWorkspaceID()
	if os.Getenv("VCR_MODE") == "REPLAYING" {
		return cwID
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	bootstrapDMSConversionWorkspaceMu.Lock()
	defer bootstrapDMSConversionWorkspaceMu.Unlock()

	if cached, ok := bootstrapDMSConversionWorkspaceCache[cwID]; ok {
		return cached
	}

	project := envvar.GetTestProjectFromEnv()
	baseURL := transport_tpg.BaseUrl(databasemigrationservice.Product, config)
	getURL := fmt.Sprintf("%sprojects/%s/locations/%s/conversionWorkspaces/%s", baseURL, project, bootstrapDMSConversionWorkspaceLocation, cwID)

	_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   project,
		RawURL:    getURL,
		UserAgent: config.UserAgent,
		Timeout:   5 * time.Minute,
	})
	if err == nil {
		bootstrapDMSConversionWorkspaceCache[cwID] = cwID
		return cwID
	}
	if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
		t.Fatalf("Bootstrapping failed. Error getting DMS conversion workspace %s in %s: %s", cwID, project, err)
	}

	createURL := fmt.Sprintf("%sprojects/%s/locations/%s/conversionWorkspaces?conversionWorkspaceId=%s", baseURL, project, bootstrapDMSConversionWorkspaceLocation, cwID)
	log.Printf("[DEBUG] Creating bootstrapped DMS conversion workspace %s in %s", cwID, project)
	op, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   project,
		RawURL:    createURL,
		UserAgent: config.UserAgent,
		Body: map[string]interface{}{
			"displayName": "Terraform Bootstrapped Conversion Workspace",
			"source": map[string]interface{}{
				"engine":  "ORACLE",
				"version": "12.2",
			},
			"destination": map[string]interface{}{
				"engine":  "POSTGRESQL",
				"version": "14.1",
			},
		},
		Timeout: 5 * time.Minute,
	})
	if err != nil {
		if !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			t.Fatalf("Bootstrapping failed. Error creating DMS conversion workspace %s in %s: %s", cwID, project, err)
		}
	} else {
		if err := databasemigrationservice.DatabaseMigrationServiceOperationWaitTime(config, op, project, "Creating bootstrapped ConversionWorkspace", config.UserAgent, bootstrapDMSConversionWorkspaceWait); err != nil {
			t.Fatalf("Bootstrapping failed. Error waiting for DMS conversion workspace %s creation in %s: %s", cwID, project, err)
		}
	}

	bootstrapDMSConversionWorkspaceCache[cwID] = cwID
	return cwID
}
