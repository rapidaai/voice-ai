package internal_assistant_service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	internal_assistant_entity "github.com/rapidaai/api/assistant-api/internal/entity/assistants"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/commons"
	gorm_models "github.com/rapidaai/pkg/models/gorm"
	type_enums "github.com/rapidaai/pkg/types/enums"
	"github.com/rapidaai/protos"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type deploymentMutation string

const (
	createAPIDeployment        deploymentMutation = "create api"
	createDebuggerDeployment   deploymentMutation = "create debugger"
	createPhoneDeployment      deploymentMutation = "create phone"
	createWebpluginDeployment  deploymentMutation = "create webplugin"
	createWhatsappDeployment   deploymentMutation = "create whatsapp"
	disableAPIDeployment       deploymentMutation = "disable api"
	disableDebuggerDeployment  deploymentMutation = "disable debugger"
	disablePhoneDeployment     deploymentMutation = "disable phone"
	disableWebpluginDeployment deploymentMutation = "disable webplugin"
	disableWhatsappDeployment  deploymentMutation = "disable whatsapp"
)

func (mutation deploymentMutation) run(
	ctx context.Context,
	service assistantDeploymentService,
	auth authentication.Principal,
	assistantID uint64,
	audio *protos.DeploymentAudioProvider,
	providerOptions []*protos.Metadata,
) error {
	switch mutation {
	case createAPIDeployment:
		_, err := service.CreateApiDeployment(ctx, auth, assistantID, nil, nil, nil, nil, nil, nil, nil, nil, nil, audio, nil)
		return err
	case createDebuggerDeployment:
		_, err := service.CreateDebuggerDeployment(ctx, auth, assistantID, nil, nil, nil, nil, nil, nil, nil, nil, nil, audio, nil)
		return err
	case createPhoneDeployment:
		_, err := service.CreatePhoneDeployment(ctx, auth, assistantID, nil, nil, nil, nil, nil, nil, nil, nil, nil, "twilio", audio, nil, providerOptions)
		return err
	case createWebpluginDeployment:
		_, err := service.CreateWebPluginDeployment(ctx, auth, assistantID, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, audio, nil)
		return err
	case createWhatsappDeployment:
		_, err := service.CreateWhatsappDeployment(ctx, auth, assistantID, nil, nil, nil, nil, nil, nil, nil, nil, nil, "twilio", providerOptions)
		return err
	case disableAPIDeployment:
		_, err := service.DisableAssistantApiDeployment(ctx, auth, assistantID)
		return err
	case disableDebuggerDeployment:
		_, err := service.DisableAssistantDebuggerDeployment(ctx, auth, assistantID)
		return err
	case disablePhoneDeployment:
		_, err := service.DisableAssistantPhoneDeployment(ctx, auth, assistantID)
		return err
	case disableWebpluginDeployment:
		_, err := service.DisableAssistantWebpluginDeployment(ctx, auth, assistantID)
		return err
	case disableWhatsappDeployment:
		_, err := service.DisableAssistantWhatsappDeployment(ctx, auth, assistantID)
		return err
	default:
		return fmt.Errorf("unknown deployment mutation %q", mutation)
	}
}

func (mutation deploymentMutation) model() interface{} {
	switch mutation {
	case createAPIDeployment, disableAPIDeployment:
		return &internal_assistant_entity.AssistantApiDeployment{}
	case createDebuggerDeployment, disableDebuggerDeployment:
		return &internal_assistant_entity.AssistantDebuggerDeployment{}
	case createPhoneDeployment, disablePhoneDeployment:
		return &internal_assistant_entity.AssistantPhoneDeployment{}
	case createWebpluginDeployment, disableWebpluginDeployment:
		return &internal_assistant_entity.AssistantWebPluginDeployment{}
	case createWhatsappDeployment, disableWhatsappDeployment:
		return &internal_assistant_entity.AssistantWhatsappDeployment{}
	default:
		return nil
	}
}

func (mutation deploymentMutation) disableMutation() deploymentMutation {
	switch mutation {
	case createAPIDeployment:
		return disableAPIDeployment
	case createDebuggerDeployment:
		return disableDebuggerDeployment
	case createPhoneDeployment:
		return disablePhoneDeployment
	case createWebpluginDeployment:
		return disableWebpluginDeployment
	case createWhatsappDeployment:
		return disableWhatsappDeployment
	default:
		return mutation
	}
}

type deploymentChildState string

const (
	deploymentWithoutChildren    deploymentChildState = ""
	deploymentWithAudio          deploymentChildState = "with audio"
	deploymentWithAudioOption    deploymentChildState = "with audio option"
	deploymentWithPhoneOption    deploymentChildState = "with phone option"
	deploymentWithWhatsappOption deploymentChildState = "with whatsapp option"
)

type deploymentRollbackCase struct {
	name            string
	caseComment     string
	failTable       string
	mutation        deploymentMutation
	audio           *protos.DeploymentAudioProvider
	providerOptions []*protos.Metadata
	childState      deploymentChildState
}

func (state deploymentChildState) seed(t *testing.T, database *gorm.DB) {
	t.Helper()
	switch state {
	case deploymentWithoutChildren:
		return
	case deploymentWithAudio:
		seedDeploymentAudio(t, database)
	case deploymentWithAudioOption:
		seedDeploymentAudio(t, database)
		require.NoError(t, database.Create(&internal_assistant_entity.AssistantDeploymentAudioOption{
			Audited:                    gorm_models.Audited{Id: 401},
			Mutable:                    gorm_models.Mutable{Status: type_enums.RECORD_ACTIVE},
			Metadata:                   gorm_models.Metadata{Key: "rapida.credential_id", Value: "7"},
			AssistantDeploymentAudioId: 301,
		}).Error)
	case deploymentWithPhoneOption:
		require.NoError(t, database.Create(&internal_assistant_entity.AssistantDeploymentTelephonyOption{
			Audited:                        gorm_models.Audited{Id: 401},
			Mutable:                        gorm_models.Mutable{Status: type_enums.RECORD_ACTIVE},
			Metadata:                       gorm_models.Metadata{Key: "phone", Value: "+10000000000"},
			AssistantDeploymentTelephonyId: 201,
		}).Error)
	case deploymentWithWhatsappOption:
		require.NoError(t, database.Create(&internal_assistant_entity.AssistantDeploymentWhatsappOption{
			Audited:                       gorm_models.Audited{Id: 401},
			Mutable:                       gorm_models.Mutable{Status: type_enums.RECORD_ACTIVE},
			Metadata:                      gorm_models.Metadata{Key: "phone", Value: "+10000000000"},
			AssistantDeploymentWhatsappId: 201,
		}).Error)
	default:
		t.Fatalf("unknown deployment child state %q", state)
	}
}

func TestAssistantDeploymentMutationsEnforceTenantOwnership(t *testing.T) {
	mutations := []deploymentMutation{
		createAPIDeployment,
		createDebuggerDeployment,
		createPhoneDeployment,
		createWebpluginDeployment,
		createWhatsappDeployment,
		disableAPIDeployment,
		disableDebuggerDeployment,
		disablePhoneDeployment,
		disableWebpluginDeployment,
		disableWhatsappDeployment,
	}
	tenantCases := []struct {
		name          string
		caseComment   string
		auth          authentication.Principal
		assistantOrg  uint64
		assistantProj uint64
		status        type_enums.RecordState
		wantError     bool
	}{
		{name: "exact tenant", caseComment: "an active Assistant in the exact authenticated tenant is mutable", auth: directProjectPrincipal(20, 10, 20), assistantOrg: 10, assistantProj: 20, status: type_enums.RECORD_ACTIVE},
		{name: "zero tenant", caseComment: "a Principal without Organization or Project context cannot mutate a deployment", auth: directUserPrincipal(1, authentication.Tenant{}), assistantOrg: 10, assistantProj: 20, status: type_enums.RECORD_ACTIVE, wantError: true},
		{name: "organization only", caseComment: "an Organization-only Principal cannot mutate a Project deployment", auth: directUserPrincipal(1, authentication.Tenant{OrganizationID: 10}), assistantOrg: 10, assistantProj: 20, status: type_enums.RECORD_ACTIVE, wantError: true},
		{name: "inactive parent", caseComment: "an inactive Assistant cannot receive deployment mutations", auth: directProjectPrincipal(20, 10, 20), assistantOrg: 10, assistantProj: 20, status: type_enums.RECORD_INACTIVE, wantError: true},
		{name: "foreign organization", caseComment: "an Assistant in another Organization cannot be mutated", auth: directProjectPrincipal(20, 11, 20), assistantOrg: 10, assistantProj: 20, status: type_enums.RECORD_ACTIVE, wantError: true},
		{name: "foreign project", caseComment: "an Assistant in another Project cannot be mutated", auth: directProjectPrincipal(30, 10, 30), assistantOrg: 10, assistantProj: 20, status: type_enums.RECORD_ACTIVE, wantError: true},
	}

	for _, mutation := range mutations {
		for _, tenantCase := range tenantCases {
			t.Run(string(mutation)+"/"+tenantCase.name, func(t *testing.T) {
				t.Log(tenantCase.caseComment)
				service, database := newAssistantDeploymentTestService(t)
				const assistantID = uint64(101)
				require.NoError(t, database.Exec(
					"INSERT INTO assistants (id, organization_id, project_id, status) VALUES (?, ?, ?, ?)",
					assistantID, tenantCase.assistantOrg, tenantCase.assistantProj, tenantCase.status,
				).Error)
				seedAssistantDeployment(t, database, mutation, assistantID)

				err := mutation.run(context.Background(), service, tenantCase.auth, assistantID, nil, nil)
				if tenantCase.wantError {
					require.Error(t, err)
				} else {
					require.NoError(t, err)
				}

				var count int64
				require.NoError(t, database.Model(mutation.model()).Count(&count).Error)
				if tenantCase.wantError {
					require.Equal(t, int64(1), count)
					var activeCount int64
					require.NoError(t, database.Model(mutation.model()).Where("status = ?", type_enums.RECORD_ACTIVE).Count(&activeCount).Error)
					require.Equal(t, int64(1), activeCount)
					return
				}
				require.Equal(t, int64(2), count)
				var nonArchivedCount int64
				require.NoError(t, database.Model(mutation.model()).Where("status <> ?", type_enums.RECORD_ARCHIEVE).Count(&nonArchivedCount).Error)
				require.Equal(t, int64(1), nonArchivedCount)
			})
		}
	}
}

func TestAssistantDeploymentMutationRollsBackChildWriteFailures(t *testing.T) {
	injectedError := errors.New("injected child write failure")
	tests := []deploymentRollbackCase{
		{
			name:        "audio row create",
			caseComment: "an audio row failure rolls back the archived API deployment and replacement",
			failTable:   "assistant_deployment_audios",
			mutation:    createAPIDeployment,
			audio:       testAudioProvider(nil),
		},
		{
			name:        "audio option create",
			caseComment: "an audio-option failure rolls back its audio row and the API replacement",
			failTable:   "assistant_deployment_audio_options",
			mutation:    createAPIDeployment,
			audio:       testAudioProvider([]*protos.Metadata{{Key: "rapida.credential_id", Value: "7"}}),
		},
		{
			name:            "phone option create",
			caseComment:     "a telephony-option failure rolls back the phone replacement",
			failTable:       "assistant_deployment_telephony_options",
			mutation:        createPhoneDeployment,
			providerOptions: []*protos.Metadata{{Key: "phone", Value: "+10000000000"}},
		},
		{
			name:            "whatsapp option create",
			caseComment:     "a WhatsApp-option failure rolls back the WhatsApp replacement",
			failTable:       "assistant_deployment_whatsapp_options",
			mutation:        createWhatsappDeployment,
			providerOptions: []*protos.Metadata{{Key: "phone", Value: "+10000000000"}},
		},
		{
			name:        "disable audio copy",
			caseComment: "an audio-copy failure rolls back the archived API deployment and inactive replacement",
			failTable:   "assistant_deployment_audios",
			mutation:    disableAPIDeployment,
			childState:  deploymentWithAudio,
		},
		{
			name:        "disable audio option copy",
			caseComment: "an audio-option copy failure rolls back the archived API deployment and copied audio",
			failTable:   "assistant_deployment_audio_options",
			mutation:    disableAPIDeployment,
			childState:  deploymentWithAudioOption,
		},
		{
			name:        "disable phone option copy",
			caseComment: "a telephony-option copy failure rolls back the archived phone deployment",
			failTable:   "assistant_deployment_telephony_options",
			mutation:    disablePhoneDeployment,
			childState:  deploymentWithPhoneOption,
		},
		{
			name:        "disable whatsapp option copy",
			caseComment: "a WhatsApp-option copy failure rolls back the archived WhatsApp deployment",
			failTable:   "assistant_deployment_whatsapp_options",
			mutation:    disableWhatsappDeployment,
			childState:  deploymentWithWhatsappOption,
		},
	}
	audioMutations := []deploymentMutation{createDebuggerDeployment, createPhoneDeployment, createWebpluginDeployment}
	for _, mutation := range audioMutations {
		tests = append(tests,
			deploymentRollbackCase{
				name:        string(mutation) + " audio row create",
				caseComment: "an audio row failure rolls back the archived " + string(mutation) + " deployment and replacement",
				failTable:   "assistant_deployment_audios",
				mutation:    mutation,
				audio:       testAudioProvider(nil),
			},
			deploymentRollbackCase{
				name:        string(mutation) + " audio option create",
				caseComment: "an audio-option failure rolls back its audio row and the " + string(mutation) + " replacement",
				failTable:   "assistant_deployment_audio_options",
				mutation:    mutation,
				audio:       testAudioProvider([]*protos.Metadata{{Key: "rapida.credential_id", Value: "7"}}),
			},
			deploymentRollbackCase{
				name:        string(mutation) + " disable audio copy",
				caseComment: "an audio-copy failure rolls back the archived " + string(mutation) + " deployment and inactive replacement",
				failTable:   "assistant_deployment_audios",
				mutation:    mutation.disableMutation(),
				childState:  deploymentWithAudio,
			},
			deploymentRollbackCase{
				name:        string(mutation) + " disable audio option copy",
				caseComment: "an audio-option copy failure rolls back the archived " + string(mutation) + " deployment and copied audio",
				failTable:   "assistant_deployment_audio_options",
				mutation:    mutation.disableMutation(),
				childState:  deploymentWithAudioOption,
			},
		)
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Log(test.caseComment)
			service, database := newAssistantDeploymentTestService(t)
			const assistantID = uint64(101)
			require.NoError(t, database.Exec(
				"INSERT INTO assistants (id, organization_id, project_id, status) VALUES (?, ?, ?, ?)",
				assistantID, 10, 20, type_enums.RECORD_ACTIVE,
			).Error)
			seedAssistantDeployment(t, database, test.mutation, assistantID)
			test.childState.seed(t, database)
			childTables := []string{
				"assistant_deployment_audios",
				"assistant_deployment_audio_options",
				"assistant_deployment_telephony_options",
				"assistant_deployment_whatsapp_options",
			}
			childCounts := make(map[string]int64, len(childTables))
			for _, table := range childTables {
				var childCount int64
				require.NoError(t, database.Table(table).Count(&childCount).Error)
				childCounts[table] = childCount
			}
			require.NoError(t, database.Callback().Create().Before("gorm:create").Register("fail_child_write", func(tx *gorm.DB) {
				if tx.Statement.Table == test.failTable {
					tx.AddError(injectedError)
				}
			}))

			err := test.mutation.run(context.Background(), service, directProjectPrincipal(20, 10, 20), assistantID, test.audio, test.providerOptions)
			require.ErrorIs(t, err, injectedError)

			var count int64
			require.NoError(t, database.Model(test.mutation.model()).Count(&count).Error)
			require.Equal(t, int64(1), count)
			var activeCount int64
			require.NoError(t, database.Model(test.mutation.model()).Where("status = ?", type_enums.RECORD_ACTIVE).Count(&activeCount).Error)
			require.Equal(t, int64(1), activeCount)
			for _, table := range childTables {
				var childCount int64
				require.NoError(t, database.Table(table).Count(&childCount).Error)
				require.Equal(t, childCounts[table], childCount, "table %s changed despite rollback", table)
			}
		})
	}
}

func TestAssistantDeploymentMutationsLockOwnedAssistantBeforeWrite(t *testing.T) {
	source, err := os.ReadFile("assistant.deployment.impl.service.go")
	require.NoError(t, err)
	methods := []string{
		"CreateApiDeployment",
		"CreateDebuggerDeployment",
		"CreatePhoneDeployment",
		"CreateWebPluginDeployment",
		"CreateWhatsappDeployment",
		"DisableAssistantApiDeployment",
		"DisableAssistantDebuggerDeployment",
		"DisableAssistantPhoneDeployment",
		"DisableAssistantWebpluginDeployment",
		"DisableAssistantWhatsappDeployment",
	}
	const ownershipQuery = `Where("id = ? AND organization_id = ? AND project_id = ? AND status = ?"`
	for _, method := range methods {
		t.Run(method, func(t *testing.T) {
			caseComment := "the mutation must lock the exact active parent tenant before any deployment write"
			t.Log(caseComment)
			startMarker := "func (eService assistantDeploymentService) " + method + "("
			start := strings.Index(string(source), startMarker)
			require.NotEqual(t, -1, start)
			body := string(source[start:])
			if end := strings.Index(body[len(startMarker):], "\nfunc "); end >= 0 {
				body = body[:len(startMarker)+end]
			}
			require.Contains(t, body, "db.Transaction(")
			require.Contains(t, body, `clause.Locking{Strength: "UPDATE"}`)
			require.Contains(t, body, ownershipQuery)
			require.Contains(t, body, "assistantId, tenant.OrganizationID, tenant.ProjectID, type_enums.RECORD_ACTIVE")
			lockIndex := strings.Index(body, `clause.Locking{Strength: "UPDATE"}`)
			archiveIndex := strings.Index(body, "archiveDeploymentRecords(")
			createIndex := strings.Index(body, "tx.Create(")
			require.Greater(t, archiveIndex, lockIndex)
			require.Greater(t, createIndex, lockIndex)
		})
	}
}

func testAudioProvider(options []*protos.Metadata) *protos.DeploymentAudioProvider {
	return &protos.DeploymentAudioProvider{
		AudioProvider: "deepgram",
		AudioOptions:  options,
		Status:        string(type_enums.RECORD_ACTIVE),
	}
}

func seedDeploymentAudio(t *testing.T, database *gorm.DB) {
	t.Helper()
	require.NoError(t, database.Create(&internal_assistant_entity.AssistantDeploymentAudio{
		Audited:               gorm_models.Audited{Id: 301},
		Mutable:               gorm_models.Mutable{Status: type_enums.RECORD_ACTIVE},
		AssistantDeploymentId: 201,
		AudioType:             "input",
		AudioProvider:         "deepgram",
	}).Error)
}

func seedAssistantDeployment(t *testing.T, database *gorm.DB, mutation deploymentMutation, assistantID uint64) {
	t.Helper()
	base := internal_assistant_entity.AssistantDeploymentBehavior{
		AssistantDeployment: internal_assistant_entity.AssistantDeployment{
			Audited:     gorm_models.Audited{Id: 201},
			Mutable:     gorm_models.Mutable{Status: type_enums.RECORD_ACTIVE},
			AssistantId: assistantID,
		},
	}
	var deployment interface{}
	switch mutation {
	case createAPIDeployment, disableAPIDeployment:
		deployment = &internal_assistant_entity.AssistantApiDeployment{AssistantDeploymentBehavior: base}
	case createDebuggerDeployment, disableDebuggerDeployment:
		deployment = &internal_assistant_entity.AssistantDebuggerDeployment{AssistantDeploymentBehavior: base}
	case createPhoneDeployment, disablePhoneDeployment:
		deployment = &internal_assistant_entity.AssistantPhoneDeployment{AssistantDeploymentBehavior: base, AssistantDeploymentTelephony: internal_assistant_entity.AssistantDeploymentTelephony{TelephonyProvider: "twilio"}}
	case createWebpluginDeployment, disableWebpluginDeployment:
		deployment = &internal_assistant_entity.AssistantWebPluginDeployment{AssistantDeploymentBehavior: base}
	case createWhatsappDeployment, disableWhatsappDeployment:
		deployment = &internal_assistant_entity.AssistantWhatsappDeployment{AssistantDeploymentBehavior: base, AssistantDeploymentWhatsapp: internal_assistant_entity.AssistantDeploymentWhatsapp{WhatsappProvider: "twilio"}}
	default:
		t.Fatalf("unknown deployment mutation %q", mutation)
	}
	require.NoError(t, database.Create(deployment).Error)
}

func newAssistantDeploymentTestService(t *testing.T) (assistantDeploymentService, *gorm.DB) {
	t.Helper()
	database, err := gorm.Open(sqlite.Open(t.TempDir()+"/assistant-deployment.db"), &gorm.Config{
		DisableForeignKeyConstraintWhenMigrating: true,
		Logger:                                   logger.Discard.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	require.NoError(t, database.Exec(`CREATE TABLE assistants (
		id INTEGER PRIMARY KEY,
		organization_id INTEGER NOT NULL,
		project_id INTEGER NOT NULL,
		status TEXT NOT NULL
	)`).Error)
	deploymentTables := map[string]string{
		"assistant_api_deployments":        "",
		"assistant_debugger_deployments":   "",
		"assistant_phone_deployments":      ", telephony_provider TEXT NOT NULL",
		"assistant_web_plugin_deployments": ", suggestions TEXT",
		"assistant_whatsapp_deployments":   ", whatsapp_provider TEXT NOT NULL",
	}
	for table, extraColumns := range deploymentTables {
		require.NoError(t, database.Exec(fmt.Sprintf(`CREATE TABLE %s (
			id INTEGER PRIMARY KEY,
			created_date DATETIME NOT NULL,
			updated_date DATETIME,
			status TEXT NOT NULL,
			created_actor_type TEXT,
			created_actor_id INTEGER,
			updated_actor_type TEXT,
			updated_actor_id INTEGER,
			assistant_id INTEGER NOT NULL,
			greeting TEXT,
			greeting_interruptible BOOLEAN,
			mistake TEXT,
			unclear_input_timeout REAL,
			unclear_input_message TEXT,
			idle_timeout INTEGER,
			idle_timeout_backoff INTEGER,
			idle_timeout_message TEXT,
			max_session_duration INTEGER%s
		)`, table, extraColumns)).Error)
	}
	require.NoError(t, database.Exec(`CREATE TABLE assistant_deployment_audios (
		id INTEGER PRIMARY KEY,
		created_date DATETIME NOT NULL,
		updated_date DATETIME,
		status TEXT NOT NULL,
		created_actor_type TEXT,
		created_actor_id INTEGER,
		updated_actor_type TEXT,
		updated_actor_id INTEGER,
		assistant_deployment_id INTEGER NOT NULL,
		audio_type TEXT NOT NULL,
		audio_provider TEXT NOT NULL
	)`).Error)
	require.NoError(t, database.Exec(`CREATE TABLE assistant_deployment_audio_options (
		id INTEGER PRIMARY KEY,
		created_date DATETIME NOT NULL,
		updated_date DATETIME,
		status TEXT NOT NULL,
		created_actor_type TEXT,
		created_actor_id INTEGER,
		updated_actor_type TEXT,
		updated_actor_id INTEGER,
		key TEXT NOT NULL,
		value TEXT NOT NULL,
		assistant_deployment_audio_id INTEGER NOT NULL,
		UNIQUE (assistant_deployment_audio_id, key)
	)`).Error)
	require.NoError(t, database.Exec(`CREATE TABLE assistant_deployment_telephony_options (
		id INTEGER PRIMARY KEY,
		created_date DATETIME NOT NULL,
		updated_date DATETIME,
		status TEXT NOT NULL,
		created_actor_type TEXT,
		created_actor_id INTEGER,
		updated_actor_type TEXT,
		updated_actor_id INTEGER,
		key TEXT NOT NULL,
		value TEXT NOT NULL,
		assistant_deployment_telephony_id INTEGER NOT NULL,
		UNIQUE (assistant_deployment_telephony_id, key)
	)`).Error)
	require.NoError(t, database.Exec(`CREATE TABLE assistant_deployment_whatsapp_options (
		id INTEGER PRIMARY KEY,
		created_date DATETIME NOT NULL,
		updated_date DATETIME,
		status TEXT NOT NULL,
		created_actor_type TEXT,
		created_actor_id INTEGER,
		updated_actor_type TEXT,
		updated_actor_id INTEGER,
		key TEXT NOT NULL,
		value TEXT NOT NULL,
		assistant_deployment_whatsapp_id INTEGER NOT NULL,
		UNIQUE (assistant_deployment_whatsapp_id, key)
	)`).Error)
	applicationLogger, err := commons.NewApplicationLogger(
		commons.EnableFile(false),
		commons.Level("error"),
	)
	require.NoError(t, err)
	return assistantDeploymentService{
		logger:   applicationLogger,
		postgres: &auditTestPostgresConnector{db: database},
	}, database
}

type deploymentMutationContextKey struct{}

func TestAssistantDeploymentMutationSerialization(t *testing.T) {
	tests := []struct {
		name        string
		caseComment string
		second      deploymentMutation
		wantStatus  type_enums.RecordState
	}{
		{
			name:        "create then create",
			caseComment: "a second create waits for the first commit and leaves only its replacement active",
			second:      createAPIDeployment,
			wantStatus:  type_enums.RECORD_ACTIVE,
		},
		{
			name:        "create then disable",
			caseComment: "a disable waits for the create commit and leaves one inactive replacement",
			second:      disableAPIDeployment,
			wantStatus:  type_enums.RECORD_INACTIVE,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Log(test.caseComment)
			service, database := newPostgresAssistantDeploymentTestService(t)
			const assistantID = uint64(101)
			require.NoError(t, database.Exec(
				"INSERT INTO assistants (id, organization_id, project_id, status) VALUES (?, ?, ?, ?)",
				assistantID, 10, 20, type_enums.RECORD_ACTIVE,
			).Error)
			require.NoError(t, database.Exec(
				"INSERT INTO assistant_api_deployments (id, created_date, status, assistant_id) VALUES (?, NOW(), ?, ?)",
				201, type_enums.RECORD_ACTIVE, assistantID,
			).Error)

			firstLocked := make(chan struct{})
			releaseFirst := make(chan struct{})
			secondQueryStarted := make(chan struct{})
			var closeOnce sync.Once
			require.NoError(t, database.Callback().Query().After("gorm:query").Register("hold_first_parent_lock", func(tx *gorm.DB) {
				if tx.Statement.Table != "assistants" || tx.Statement.Context.Value(deploymentMutationContextKey{}) != "first" {
					return
				}
				closeOnce.Do(func() { close(firstLocked) })
				<-releaseFirst
			}))
			var secondOnce sync.Once
			require.NoError(t, database.Callback().Query().Before("gorm:query").Register("signal_second_parent_query", func(tx *gorm.DB) {
				if tx.Statement.Table == "assistants" && tx.Statement.Context.Value(deploymentMutationContextKey{}) == "second" {
					secondOnce.Do(func() { close(secondQueryStarted) })
				}
			}))

			auth := directProjectPrincipal(20, 10, 20)
			firstResult := make(chan error, 1)
			go func() {
				ctx := context.WithValue(context.Background(), deploymentMutationContextKey{}, "first")
				_, err := service.CreateApiDeployment(ctx, auth, assistantID, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
				firstResult <- err
			}()
			select {
			case <-firstLocked:
			case <-time.After(5 * time.Second):
				t.Fatal("first mutation did not acquire the Assistant row lock")
			}

			secondResult := make(chan error, 1)
			go func() {
				ctx := context.WithValue(context.Background(), deploymentMutationContextKey{}, "second")
				secondResult <- test.second.run(ctx, service, auth, assistantID, nil, nil)
			}()
			select {
			case <-secondQueryStarted:
			case <-time.After(5 * time.Second):
				t.Fatal("second mutation did not reach the Assistant row lock query")
			}
			select {
			case err := <-secondResult:
				t.Fatalf("second mutation completed before the first released its lock: %v", err)
			case <-time.After(200 * time.Millisecond):
			}

			close(releaseFirst)
			require.NoError(t, <-firstResult)
			select {
			case err := <-secondResult:
				require.NoError(t, err)
			case <-time.After(5 * time.Second):
				t.Fatal("second mutation did not complete after the first committed")
			}

			var nonArchivedCount int64
			require.NoError(t, database.Table("assistant_api_deployments").
				Where("status <> ?", type_enums.RECORD_ARCHIEVE).
				Count(&nonArchivedCount).Error)
			require.Equal(t, int64(1), nonArchivedCount)
			var finalStatus type_enums.RecordState
			require.NoError(t, database.Table("assistant_api_deployments").
				Select("status").
				Where("status <> ?", type_enums.RECORD_ARCHIEVE).
				Scan(&finalStatus).Error)
			require.Equal(t, test.wantStatus, finalStatus)
		})
	}
}

func newPostgresAssistantDeploymentTestService(t *testing.T) (assistantDeploymentService, *gorm.DB) {
	t.Helper()
	dsn := os.Getenv("ASSISTANT_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("ASSISTANT_TEST_POSTGRES_DSN is required for PostgreSQL serialization coverage")
	}
	admin, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Discard.LogMode(logger.Silent)})
	require.NoError(t, err)
	schema := fmt.Sprintf("assistant_deployment_test_%d", time.Now().UnixNano())
	require.NoError(t, admin.Exec("CREATE SCHEMA "+schema).Error)
	t.Cleanup(func() {
		require.NoError(t, admin.Exec("DROP SCHEMA "+schema+" CASCADE").Error)
	})

	parsedDSN, err := url.Parse(dsn)
	require.NoError(t, err)
	query := parsedDSN.Query()
	query.Set("search_path", schema)
	parsedDSN.RawQuery = query.Encode()
	database, err := gorm.Open(postgres.Open(parsedDSN.String()), &gorm.Config{Logger: logger.Discard.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDatabase, err := database.DB()
	require.NoError(t, err)
	sqlDatabase.SetMaxOpenConns(4)

	require.NoError(t, database.Exec(`CREATE TABLE assistants (
		id BIGINT PRIMARY KEY,
		organization_id BIGINT NOT NULL,
		project_id BIGINT NOT NULL,
		status VARCHAR(50) NOT NULL
	)`).Error)
	require.NoError(t, database.Exec(`CREATE TABLE assistant_api_deployments (
		id BIGINT PRIMARY KEY,
		created_date TIMESTAMP NOT NULL,
		updated_date TIMESTAMP,
		status VARCHAR(50) NOT NULL,
		created_actor_type VARCHAR(32),
		created_actor_id BIGINT,
		updated_actor_type VARCHAR(32),
		updated_actor_id BIGINT,
		assistant_id BIGINT NOT NULL,
		greeting TEXT,
		greeting_interruptible BOOLEAN,
		mistake TEXT,
		unclear_input_timeout DOUBLE PRECISION,
		unclear_input_message TEXT,
		idle_timeout BIGINT,
		idle_timeout_backoff BIGINT,
		idle_timeout_message TEXT,
		max_session_duration BIGINT
	)`).Error)
	require.NoError(t, database.Exec(`CREATE TABLE assistant_deployment_audios (
		id BIGINT PRIMARY KEY,
		created_date TIMESTAMP NOT NULL,
		updated_date TIMESTAMP,
		status VARCHAR(50) NOT NULL,
		created_actor_type VARCHAR(32),
		created_actor_id BIGINT,
		updated_actor_type VARCHAR(32),
		updated_actor_id BIGINT,
		assistant_deployment_id BIGINT NOT NULL,
		audio_type VARCHAR(50) NOT NULL,
		audio_provider VARCHAR(50) NOT NULL
	)`).Error)
	require.NoError(t, database.Exec(`CREATE TABLE assistant_deployment_audio_options (
		id BIGINT PRIMARY KEY,
		created_date TIMESTAMP NOT NULL,
		updated_date TIMESTAMP,
		status VARCHAR(50) NOT NULL,
		created_actor_type VARCHAR(32),
		created_actor_id BIGINT,
		updated_actor_type VARCHAR(32),
		updated_actor_id BIGINT,
		key VARCHAR(200) NOT NULL,
		value TEXT NOT NULL,
		assistant_deployment_audio_id BIGINT NOT NULL,
		UNIQUE (assistant_deployment_audio_id, key)
	)`).Error)
	applicationLogger, err := commons.NewApplicationLogger(commons.EnableFile(false), commons.Level("error"))
	require.NoError(t, err)
	return assistantDeploymentService{
		logger:   applicationLogger,
		postgres: &auditTestPostgresConnector{db: database},
	}, database
}
