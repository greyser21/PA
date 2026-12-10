package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"log"
	"net/http"
	"net/smtp"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var appCfg Config

// PDF-BEGIN (PDF minimal écrit à la main : police Helvetica, texte en cp1252)
func pdfEsc(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '(' || r == ')' || r == '\\':
			b.WriteByte('\\')
			b.WriteByte(byte(r))
		case r == '€':
			b.WriteByte(0x80)
		case r < 0x20:
			b.WriteByte(' ')
		case r < 0x100:
			b.WriteByte(byte(r))
		default:
			b.WriteByte('?')
		}
	}
	return b.String()
}

func makePDF(lines []string) []byte {
	var c bytes.Buffer
	y := 800
	for i, l := range lines {
		size := 11
		if i == 0 {
			size = 20
		}
		fmt.Fprintf(&c, "BT /F1 %d Tf 50 %d Td (%s) Tj ET\n", size, y, pdfEsc(l))
		y -= size + 14
	}
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", c.Len(), c.String()),
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offs := []int{}
	for i, o := range objs {
		offs = append(offs, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, x)
	return b.Bytes()
}

// PDF-END

// storeDocument génère le PDF, en conserve un double sur disque et l'enregistre dans la table documents.
func storeDocument(uid int, typ, nom string, lines []string, tid int) ([]byte, bool) {
	pdf := makePDF(lines)
	dir := appCfg.StorageDir
	if dir == "" {
		dir = "data/documents"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Println("document:", err)
		return nil, false
	}
	path := filepath.Join(dir, nom+".pdf")
	if err := os.WriteFile(path, pdf, 0o644); err != nil {
		log.Println("document:", err)
		return nil, false
	}
	var t any
	if tid > 0 {
		t = tid
	}
	db.Exec("INSERT INTO documents(user_id,type,nom,chemin,transaction_id) VALUES(?,?,?,?,?)", uid, typ, nom, path, t)
	return pdf, true
}

func sendInvoiceMail(to, num string, pdf []byte) error {
	m := appCfg.SMTP
	if m.Host == "" {
		m.Host, m.Port = "mail", 1025 // Mailpit du docker-compose par défaut
	}
	if m.Port == 0 {
		m.Port = 25
	}
	if m.From == "" {
		m.From = "factures@upcycleconnect.test"
	}
	bd := "UCBOUNDARY"
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: =?UTF-8?B?%s?=\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=%s\r\n\r\n",
		m.From, to, base64.StdEncoding.EncodeToString([]byte("Votre facture "+num)), bd)
	fmt.Fprintf(&b, "--%s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\nBonjour,\r\n\r\nMerci pour votre achat. Votre facture %s est jointe.\r\n\r\nUpcycleConnect\r\n", bd, num)
	fmt.Fprintf(&b, "--%s\r\nContent-Type: application/pdf; name=\"%s.pdf\"\r\nContent-Transfer-Encoding: base64\r\nContent-Disposition: attachment; filename=\"%s.pdf\"\r\n\r\n", bd, num, num)
	enc := base64.StdEncoding.EncodeToString(pdf)
	for len(enc) > 76 {
		b.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	b.WriteString(enc + "\r\n--" + bd + "--\r\n")
	var auth smtp.Auth
	if m.User != "" {
		auth = smtp.PlainAuth("", m.User, m.Password, m.Host)
	}
	return smtp.SendMail(fmt.Sprintf("%s:%d", m.Host, m.Port), auth, m.From, []string{to}, b.Bytes())
}

// createInvoice : appelée une fois le paiement confirmé. PDF + copie conservée + e-mail au client.
func createInvoice(tid, uid int, tt string, ref int, montant float64) {
	var email string
	db.QueryRow("SELECT email FROM users WHERE id=?", uid).Scan(&email)
	desc := "Prestation UpcycleConnect"
	switch tt {
	case "achat_objet":
		db.QueryRow("SELECT titre FROM annonces WHERE id=?", ref).Scan(&desc)
	case "formation":
		db.QueryRow("SELECT titre FROM activites WHERE id=?", ref).Scan(&desc)
	case "publicite":
		db.QueryRow("SELECT IFNULL(titre,'Contrat') FROM contrats WHERE id=?", ref).Scan(&desc)
	}
	num := fmt.Sprintf("FA-%d-%06d", time.Now().Year(), tid)
	ht := montant / 1.2
	pdf, ok := storeDocument(uid, "facture", num, []string{"FACTURE " + num, "UpcycleConnect - 174 rue La Fayette, 75010 Paris", "",
		"Date : " + time.Now().Format("02/01/2006"), "Client : " + email, "", "Désignation : " + desc,
		fmt.Sprintf("Montant HT : %.2f €", ht), fmt.Sprintf("TVA 20 %% : %.2f €", montant-ht), fmt.Sprintf("Total TTC : %.2f €", montant), "",
		"Paiement reçu par carte via Stripe. Merci pour votre confiance."}, tid)
	if !ok {
		return
	}
	if err := sendInvoiceMail(email, num, pdf); err != nil {
		log.Println("mail facture:", err)
	}
}

func registerInvoices(mux *http.ServeMux, cfg Config) {
	appCfg = cfg
	mux.HandleFunc("GET /api/documents", func(w http.ResponseWriter, r *http.Request) {
		if uid := need(w, r); uid != 0 {
			out(w, 200, rows("SELECT id,type,nom,created FROM documents WHERE user_id=? ORDER BY id DESC", uid))
		}
	})
	mux.HandleFunc("GET /api/documents/{id}/pdf", func(w http.ResponseWriter, r *http.Request) {
		uid, role := who(r)
		var path string
		if uid == 0 || db.QueryRow("SELECT chemin FROM documents WHERE id=? AND (user_id=? OR ?='admin')", r.PathValue("id"), uid, role).Scan(&path) != nil {
			out(w, 404, map[string]string{"error": "not found"})
			return
		}
		data, err := os.ReadFile(path)
		if err != nil {
			out(w, 404, map[string]string{"error": "missing file"})
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Write(data)
	})
}
