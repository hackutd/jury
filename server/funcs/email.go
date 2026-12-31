package funcs

import (
	"bytes"
	"crypto/tls"
	_ "embed"
	"fmt"
	"html/template"
	"net"
	"net/smtp"
	"server/config"
	"server/models"
	"time"

	"github.com/sendgrid/sendgrid-go"
	"github.com/sendgrid/sendgrid-go/helpers/mail"
)

//go:embed email.html
var emailTemplateHTML string

var emailTemplate = template.Must(template.New("email.html").Parse(emailTemplateHTML))

// CheckEmail checks to see if the email is valid
func CheckEmail(email string) bool {
	_, err := mail.ParseEmail(email)
	return err == nil
}

// SendJudgeEmail sends an email to the judge with their code
func SendJudgeEmail(judge *models.Judge, hostname string) error {
	// If sendgrid API key exists, send email with sendgrid
	sendgridApiKey := config.GetOptEnv("SENDGRID_API_KEY", "")
	if sendgridApiKey != "" {
		return sendgridEmail(sendgridApiKey, judge, hostname)
	}

	// Sender info
	from := config.GetEnv("EMAIL_FROM")
	username := config.GetEnv("EMAIL_USERNAME")
	password := config.GetEnv("EMAIL_PASSWORD")

	// Receiver info
	to := []string{
		judge.Email,
	}

	// SMTP server configuration
	smtpHost := config.GetEnv("EMAIL_HOST")
	smtpPort := config.GetOptEnv("EMAIL_PORT", "587")

	// Auth
	auth := smtp.PlainAuth("jury", username, password, smtpHost)

	// Other info
	appName := config.GetOptEnv("VITE_JURY_NAME", "Jury")

	// Message body
	var body bytes.Buffer
	mimeHeaders := "MIME-version: 1.0;\nContent-Type: text/html; charset=\"UTF-8\";\n\n"
	body.Write([]byte(fmt.Sprintf("Subject: Jury Judging Platform [%s] \n%s\n\n", appName, mimeHeaders)))

	// Fill Template
	html, err := FillTemplate(judge.Name, hostname, judge.Code, appName)
	if err != nil {
		return err
	}
	body.Write(html)

	// Send email!
	err = sendEmailWithTimeout(smtpHost, smtpPort, auth, from, to, body.Bytes())
	return err
}

// FillTemplate fills the embedded email template with the given data
func FillTemplate(name string, baseUrl string, code string, appName string) ([]byte, error) {
	var body bytes.Buffer

	err := emailTemplate.Execute(&body, struct {
		Name      string
		BaseUrl   string
		CodeLeft  string
		CodeRight string
		Code      string
		AppName   string
	}{
		Name:      name,
		BaseUrl:   baseUrl,
		CodeLeft:  code[:4],
		CodeRight: code[4:],
		Code:      code,
		AppName:   appName,
	})
	if err != nil {
		return nil, err
	}

	return body.Bytes(), nil
}

// Send email with Sendgrid
func sendgridEmail(sendgridApiKey string, judge *models.Judge, hostname string) error {
	appName := config.GetOptEnv("VITE_JURY_NAME", "Jury")

	from := mail.NewEmail(config.GetOptEnv("EMAIL_FROM_NAME", "Jury"), config.GetEnv("EMAIL_FROM"))
	subject := "Jury Judging Platform [" + appName + "]"
	to := mail.NewEmail(judge.Name, judge.Email)

	htmlContent, err := FillTemplate(judge.Name, hostname, judge.Code, appName)
	if err != nil {
		return err
	}

	message := mail.NewSingleEmail(from, subject, to, "", string(htmlContent))
	client := sendgrid.NewSendClient(sendgridApiKey)
	_, err = client.Send(message)
	return err
}

const smtpTimeout = 5 * time.Second

func sendEmailWithTimeout(host string, port string, auth smtp.Auth, from string, to []string, body []byte) error {
	return sendEmail(host, port, smtpTimeout, auth, from, to, body)
}

func sendEmail(host string, port string, timeout time.Duration, auth smtp.Auth, from string, to []string, body []byte) error {
	// Dial SMTP with timeout
	conn, err := net.DialTimeout("tcp", host+":"+port, timeout)
	if err != nil {
		return fmt.Errorf("failed to connect to email server: %v", err)
	}
	defer conn.Close()

	// Bound the entire SMTP session so a stalled server cannot hold the request open indefinitely.
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return fmt.Errorf("failed to set email connection deadline: %v", err)
	}

	// Create SMTP client
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return fmt.Errorf("failed to create SMTP client: %v", err)
	}
	defer client.Quit()

	// Initiate TLS connection
	tlsConfig := &tls.Config{
		InsecureSkipVerify: true, // Set to true for self-signed certificates, but ideally use false and verify the server's certificate
		ServerName:         host,
	}
	if err := client.StartTLS(tlsConfig); err != nil {
		return fmt.Errorf("failed to start email TLS client: %v", err)
	}

	// Authenticate
	if err := client.Auth(auth); err != nil {
		return fmt.Errorf("failed to authenticate SMTP client: %v", err)
	}

	// Set the sender and recipient
	if err := client.Mail(from); err != nil {
		return fmt.Errorf("failed to set email sender: %v", err)
	}
	for _, addr := range to {
		if err := client.Rcpt(addr); err != nil {
			return fmt.Errorf("failed to set email recipient: %v", err)
		}
	}

	// Send the email body
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("failed to get email writer: %v", err)
	}
	_, err = writer.Write(body)
	if err != nil {
		return fmt.Errorf("failed to write email body: %v", err)
	}
	err = writer.Close()
	if err != nil {
		return fmt.Errorf("failed to close email writer: %v", err)
	}

	return nil
}
