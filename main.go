package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	gmail "google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"
)

type SendRequest struct {
	RefreshToken string `json:"refresh_token"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	From         string `json:"from"` // optional; if blank, “me”
	To           string `json:"to"`
	Subject      string `json:"subject"`
	Body         string `json:"body"`
}

func getClientWithRefresh(ctx context.Context, req *SendRequest) (*http.Client, error) {
	config := &oauth2.Config{
		ClientID:     req.ClientID,
		ClientSecret: req.ClientSecret,
		Endpoint:     google.Endpoint,
		RedirectURL:  "", // not needed for refresh token flow
		Scopes:       []string{gmail.GmailSendScope, gmail.GmailReadonlyScope},
	}

	token := &oauth2.Token{
		RefreshToken: req.RefreshToken,
	}

	// TokenSource auto-handles refresh if needed
	ts := config.TokenSource(ctx, token)
	client := oauth2.NewClient(ctx, ts)

	// Optionally get the new token (to update your DB)
	newTok, err := ts.Token()
	if err != nil {
		return nil, err
	}
	log.Printf("Obtained access_token (expires at %v)", newTok.Expiry)
	// Here you could persist newTok.AccessToken / newTok.Expiry maybe

	return client, nil
}

func encodeMessage(from, to, subject, body string) string {
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nContent-Type: text/plain; charset=\"UTF-8\"\r\n\r\n%s",
		from, to, subject, body)
	return base64.URLEncoding.EncodeToString([]byte(msg))
}

func sendMail(ctx context.Context, client *http.Client, req *SendRequest) error {
	srv, err := gmail.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		return fmt.Errorf("gmail.NewService: %w", err)
	}

	user := "me"
	if req.From != "" {
		// Gmail API requires 'me' or special user; assuming 'me'
		user = "me"
	}

	raw := encodeMessage(req.From, req.To, req.Subject, req.Body)
	message := &gmail.Message{Raw: raw}
	_, err = srv.Users.Messages.Send(user, message).Do()
	if err != nil {
		return fmt.Errorf("Users.Messages.Send: %w", err)
	}
	return nil
}

func handler(w http.ResponseWriter, r *http.Request) {
	// Simple concurrency: read body, parse request, send email
	ctx := r.Context()

	var req SendRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	// Validate fields
	if req.RefreshToken == "" || req.ClientID == "" || req.ClientSecret == "" || req.To == "" || req.Subject == "" || req.Body == "" {
		http.Error(w, "missing required fields", http.StatusBadRequest)
		return
	}

	// Use a WaitGroup if you want to send in parallel batches, but here single send
	err := sendMail(ctx, nil, &req) // ← we pass nil client for now, so getClient will handle
	if err != nil {
		log.Printf("Error sendMail: %v", err)
		http.Error(w, "failed to send email", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status":"sent"}`))
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	http.HandleFunc("/send", handler)

	log.Printf("Starting server on :%s", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("ListenAndServe: %v", err)
	}
}
