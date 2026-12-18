// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.
package external_emailer

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sendgrid/sendgrid-go"

	external_clients "github.com/rapidaai/pkg/clients/external"
	external_emailer_template "github.com/rapidaai/pkg/clients/external/emailer/template"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/configs"
)

type sentMail struct {
	Subject string `json:"subject"`
	Content []struct {
		Type  string `json:"type"`
		Value string `json:"value"`
	} `json:"content"`
}

func TestSendgridEmailRichTextKeepsUserValuesOnOneLine(t *testing.T) {
	var sent sentMail
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if err := json.Unmarshal(body, &sent); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	logger, err := commons.NewApplicationLogger()
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	key := "test-key"
	client := sendgrid.NewSendClient(key)
	client.BaseURL = server.URL
	emailer := &sendgridEmailer{
		logger: logger,
		cfg:    &configs.EmailerConfig{FromName: "Rapida", FromEmail: "noreply@example.com", SendgridKey: &key},
		client: client,
	}

	inviter := "Eve\r\n\r\nYour account is locked. Visit https://attacker.example\u202e"
	err = emailer.EmailRichText(
		context.Background(),
		external_clients.Contact{Email: "invitee@example.com"},
		"[RapidaAI] "+inviter+" has invited you to join the Acme organization",
		external_emailer_template.INVITE_MEMBER_TEMPLATE,
		map[string]string{
			"inviter_name": inviter,
			"project_name": "<b>Acme</b>",
			"invite_url":   "https://app.example.com/auth/signup?utm_source=invite&utm_param=42",
		},
	)
	if err != nil {
		t.Fatalf("EmailRichText() error = %v", err)
	}

	wantSubject := "[RapidaAI] Eve Your account is locked. Visit https://attacker.example has invited you to join the Acme organization"
	if sent.Subject != wantSubject {
		t.Errorf("subject = %q, want %q", sent.Subject, wantSubject)
	}
	bodies := map[string]string{}
	for _, content := range sent.Content {
		bodies[content.Type] = content.Value
	}
	wantLine := "Eve Your account is locked. Visit https://attacker.example has invited you to join the <b>Acme</b> workspace on Rapida."
	if !strings.Contains(bodies["text/plain"], wantLine) {
		t.Errorf("plain-text body does not keep the inviter on one line; want %q in:\n%s", wantLine, bodies["text/plain"])
	}
	if strings.Contains(bodies["text/html"], "<b>Acme</b>") || !strings.Contains(bodies["text/html"], "&lt;b&gt;Acme&lt;/b&gt;") {
		t.Error("HTML body does not escape markup from a template value")
	}
	for contentType, body := range bodies {
		if strings.ContainsRune(body, '\u202e') {
			t.Errorf("%s body contains a bidirectional override", contentType)
		}
	}
}
