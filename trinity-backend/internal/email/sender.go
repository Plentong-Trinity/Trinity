package email

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"mime"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"
)

const DefaultRecipient = "stjosephweb03@gmail.com"

type BookingEmailData struct {
	Subject          string
	ApplicantName    string
	ApplicantEmail   string
	BookingReference string
	BookingStatus    string
	Venue            string
	BookingDate      string
	StartTime        string
	EndTime          string
	AdminReply       string
	AdditionalInfo   string
}

type Sender struct {
	credentialsPath string
	tokenPath       string
	senderAddress   string
	recipient       string
}

func NewSender() *Sender {
	credentialsPath := "credentials.json"

	tokenPath := "token.json"

	recipient := strings.TrimSpace(os.Getenv("EMAIL_RECIPIENT"))
	if recipient == "" {
		recipient = DefaultRecipient
	}

	return &Sender{
		credentialsPath: credentialsPath,
		tokenPath:       tokenPath,
		senderAddress:   strings.TrimSpace(os.Getenv("GMAIL_SENDER")),
		recipient:       recipient,
	}
}

func (s *Sender) Send(ctx context.Context, replyTo, name, subject, message string) error {
	return s.send(ctx, s.recipient, replyTo, name, subject, message, "text/plain")
}

func (s *Sender) SendHTML(ctx context.Context, to, replyTo, name, subject, message string) error {
	return s.send(ctx, to, replyTo, name, subject, message, "text/html")
}

func (s *Sender) send(
	ctx context.Context,
	to, replyTo, name, subject, message, contentType string,
) error {
	toAddress, err := mail.ParseAddress(strings.TrimSpace(to))
	if err != nil {
		return fmt.Errorf("invalid email recipient: %w", err)
	}
	if strings.ContainsAny(subject, "\r\n") {
		return fmt.Errorf("email subject cannot contain newlines")
	}

	credentials, err := os.ReadFile(s.credentialsPath)
	if err != nil {
		return fmt.Errorf("read Gmail credentials: %w", err)
	}

	config, err := google.ConfigFromJSON(credentials, gmail.GmailSendScope)
	if err != nil {
		return fmt.Errorf("parse Gmail credentials: %w", err)
	}

	client, err := s.gmailClient(ctx, config)
	if err != nil {
		return err
	}
	service, err := gmail.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		return fmt.Errorf("create Gmail client: %w", err)
	}

	headers := []string{
		"To: " + toAddress.String(),
		"Subject: " + mimeEncodedHeader(subject),
		"MIME-Version: 1.0",
		"Content-Type: " + contentType + "; charset=\"UTF-8\"",
	}
	if s.senderAddress != "" {
		fromAddress, err := mail.ParseAddress(s.senderAddress)
		if err != nil {
			return fmt.Errorf("invalid Gmail sender address: %w", err)
		}
		headers = append(headers, "From: "+fromAddress.String())
	}
	if replyTo != "" {
		replyToAddress, err := mail.ParseAddress(strings.TrimSpace(replyTo))
		if err != nil {
			return fmt.Errorf("invalid reply-to address: %w", err)
		}
		if strings.TrimSpace(name) != "" {
			replyToAddress.Name = strings.TrimSpace(name)
		}
		headers = append(headers, "Reply-To: "+replyToAddress.String())
	}

	rawMessage := strings.Join(headers, "\r\n") + "\r\n\r\n" + message
	raw := base64.RawURLEncoding.EncodeToString([]byte(rawMessage))

	if _, err := service.Users.Messages.Send("me", &gmail.Message{Raw: raw}).Context(ctx).Do(); err != nil {
		return fmt.Errorf("send Gmail message: %w", err)
	}
	return nil
}

func RenderBookingStatusEmail(data BookingEmailData, emailTemplate string) (string, error) {
	templatePath := filepath.Join("templates", "booking", emailTemplate+".html")
	content, err := os.ReadFile(templatePath)
	if err != nil {
		return "", fmt.Errorf("read booking email template: %w", err)
	}

	tmpl, err := template.New(filepath.Base(templatePath)).Parse(string(content))
	if err != nil {
		return "", fmt.Errorf("parse booking email template: %w", err)
	}

	var message strings.Builder
	if err := tmpl.Execute(&message, data); err != nil {
		return "", fmt.Errorf("render booking email template: %w", err)
	}
	return message.String(), nil
}

func mimeEncodedHeader(value string) string {
	return mime.QEncoding.Encode("UTF-8", value)
}

func (s *Sender) gmailClient(ctx context.Context, config *oauth2.Config) (*http.Client, error) {
	token, err := tokenFromFile(s.tokenPath)
	if err != nil {
		return nil, fmt.Errorf("read Gmail token: %w", err)
	}

	tokenSource := &persistentTokenSource{
		source: config.TokenSource(ctx, token),
		token:  token,
		path:   s.tokenPath,
	}
	return oauth2.NewClient(ctx, oauth2.ReuseTokenSource(token, tokenSource)), nil
}

type persistentTokenSource struct {
	source oauth2.TokenSource
	token  *oauth2.Token
	path   string
	mu     sync.Mutex
}

func (p *persistentTokenSource) Token() (*oauth2.Token, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	newToken, err := p.source.Token()
	if err != nil {
		return nil, fmt.Errorf("refresh OAuth token: %w", err)
	}
	if newToken.RefreshToken == "" {
		newToken.RefreshToken = p.token.RefreshToken
	}

	if newToken.AccessToken != p.token.AccessToken ||
		newToken.RefreshToken != p.token.RefreshToken ||
		!newToken.Expiry.Equal(p.token.Expiry) {
		if err := saveToken(p.path, newToken); err != nil {
			return nil, fmt.Errorf("persist refreshed token: %w", err)
		}
		p.token = newToken
	}

	return newToken, nil
}

func tokenFromFile(path string) (*oauth2.Token, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	token := &oauth2.Token{}
	if err := json.NewDecoder(file).Decode(token); err != nil {
		return nil, fmt.Errorf("decode OAuth token: %w", err)
	}
	return token, nil
}

func saveToken(path string, token *oauth2.Token) error {
	data, err := json.MarshalIndent(token, "", "  ")
	if err != nil {
		return fmt.Errorf("encode OAuth token: %w", err)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create token directory: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".token-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary token file: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return fmt.Errorf("secure temporary token file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temporary token file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temporary token file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary token file: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("replace token file: %w", err)
	}
	return nil
}
