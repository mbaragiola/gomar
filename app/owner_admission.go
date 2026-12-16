package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/mail"
	"os/exec"
	"strings"
	"time"
	"unicode"
)

type ownerAdmission struct {
	Operator         string
	OperatorPassword string
	Email            string
	Password         string
	Tenant           string
	CUIT             string
	Outlet           string
}

func (in *ownerAdmission) valid() bool {
	var err error
	in.CUIT, err = normalizeCUIT(in.CUIT)
	if err != nil {
		return false
	}
	for _, v := range []string{in.Tenant, in.Outlet, in.Email, in.Operator} {
		if len(v) == 0 || len(v) > 254 || strings.TrimSpace(v) != v || strings.IndexFunc(v, unicode.IsControl) >= 0 {
			return false
		}
	}
	a, err := mail.ParseAddress(in.Email)
	return err == nil && a.Address == in.Email && !strings.ContainsAny(in.Email, " ,;<>") && len(validatePasswordField(in.Password)) == 0 && len(validateNewAdminPassword(in.Password, in.Email)) == 0
}

func admitFirstOwner(db *sql.DB, input io.Reader, output io.Writer) error {
	lines := bufio.NewScanner(input)
	var in ownerAdmission
	if !lines.Scan() || decodeJSON(lines.Bytes(), &in) != nil || !in.valid() {
		return errors.New("invalid owner, business or password")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var operator int64
	var hash string
	if db.QueryRowContext(ctx, "SELECT id,password FROM users WHERE username=$1 AND active AND staff AND superuser", in.Operator).Scan(&operator, &hash) != nil || !verifyPassword(hash, in.OperatorPassword) {
		return errors.New("administrator verification failed")
	}
	// Only this process can accept the single answer. Do not hold a database
	// connection while waiting for the owner or pass the DSN to the mailer.
	n, err := rand.Int(rand.Reader, big.NewInt(100000000))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%08d", n)
	cmd := exec.CommandContext(ctx, "sendmail", "-i", "-t")
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	cmd.Stdin = strings.NewReader(fmt.Sprintf("To: %s\r\nSubject: Verificacion de titular de Turnate\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\nSi pediste el alta de %s (CUIT %s), local %s, confirmá este código con el operador de Turnate dentro de 10 minutos. Si no lo pediste, ignorá este mensaje.\r\n%s\r\n", in.Email, in.Tenant, in.CUIT, in.Outlet, code))
	if cmd.Run() != nil {
		return errors.New("could not submit verification email")
	}
	deadline := time.Now().Add(10 * time.Minute)
	fmt.Fprintln(output, "Email submitted")
	if !lines.Scan() || !time.Now().Before(deadline) || subtle.ConstantTimeCompare(lines.Bytes(), []byte(code)) != 1 {
		return errors.New("incorrect or expired owner code")
	}
	if err = in.create(db, operator, hash); err != nil {
		return errors.New("owner admission failed, check the account, CUIT and audit permissions")
	}
	fmt.Fprintln(output, "Owner and initial outlet created")
	return nil
}

func (in ownerAdmission) create(db *sql.DB, operator int64, hash string) error {
	password := encodePassword(in.Password)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=$1 AND username=$2 AND password=$3 AND active AND staff AND superuser FOR SHARE`, operator, in.Operator, hash).Scan(&operator); err != nil {
		return err
	}
	now := time.Now().UTC()
	var owner, entity, outlet, member int64
	if err = tx.QueryRowContext(ctx, `INSERT INTO users(username,password,active,staff,superuser,record_id)
 VALUES($1,$2,true,false,false,$3) RETURNING id`, in.Email, password, newRecordUUIDv7(now)).Scan(&owner); err != nil {
		return err
	}
	if err = tx.QueryRowContext(ctx, `INSERT INTO entities(name,cuit,active,record_id) VALUES($1,$2,true,$3) RETURNING id`, in.Tenant, in.CUIT, newRecordUUIDv7(now)).Scan(&entity); err != nil {
		return err
	}
	if err = tx.QueryRowContext(ctx, `INSERT INTO memberships(user_id,entity_id,role,active,record_id) VALUES($1,$2,'administration',true,$3) RETURNING id`, owner, entity, newRecordUUIDv7(now)).Scan(&member); err != nil {
		return err
	}
	if err = tx.QueryRowContext(ctx, `INSERT INTO outlets(entity_id,name,active,record_id) VALUES($1,$2,true,$3) RETURNING id`, entity, in.Outlet, newRecordUUIDv7(now)).Scan(&outlet); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO access_events(entity_id,membership_id,actor_id,action,before,after,occurred_at,record_id)
 VALUES($1,$2,$3,'create_membership','{}',json_build_object('role','administration','active',true,'outlet_ids',json_build_array(),
 'operator',$4::text,'verified_owner_email',$5::text,'tenant',$6::text)::text,$7,$8)`, entity, member, operator, in.Operator, in.Email, in.Tenant, now.Format(time.RFC3339Nano), newRecordUUIDv7(now))
	if err != nil {
		return err
	}
	if err = grantNewOutlet(ctx, tx, entity, outlet, member, operator); err != nil {
		return err
	}
	return tx.Commit()
}
