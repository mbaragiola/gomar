package main

import (
	"slices"
	"testing"
)

func TestPostgresMCPRecordUUIDUpgrade(t *testing.T) {
	ctx, db := testPostgresDB(t)
	previous := slices.Index(postgresMigrationNames, "062_mcp_record_uuids.sql")
	if err := migratePostgresThrough(ctx, db, postgresMigrationNames[:previous]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users(id,username,password,active,staff,superuser) VALUES (1,'fixture-mcp','invalid',TRUE,FALSE,FALSE);
		INSERT INTO entities(id,name,cuit,active) VALUES (1,'Fixture','00000000001',TRUE);
		INSERT INTO outlets(id,entity_id,name,active) VALUES (1,1,'Fixture',TRUE);
		INSERT INTO mcp_wiki_proposal_tokens(id,actor_id,entity_id,outlet_id,token_hash,password_digest,issued_at,expires_at)
		    VALUES (1,1,1,1,decode(repeat('01',32),'hex'),decode(repeat('23',32),'hex'),1,901);
		INSERT INTO mcp_wiki_proposals(id,token_id,actor_id,entity_id,outlet_id,request_id,digest,title,body,status,created_at,expires_at)
		    VALUES (1,1,1,1,1,'11111111-1111-4111-8111-111111111111',decode(repeat('45',32),'hex'),'Old','Draft','pending',1,901);
		INSERT INTO mcp_proposal_sessions(id,actor_id,entity_id,outlet_id,login_hash,bearer_hash,password_digest,issued_at,expires_at)
		    VALUES (1,1,1,1,decode(repeat('00',32),'hex'),decode(repeat('aa',32),'hex'),decode(repeat('23',32),'hex'),1,901);
		INSERT INTO mcp_proposal_session_actions VALUES (1,'pos_product_rename');
		INSERT INTO mcp_pos_rename_proposals(id,session_id,actor_id,entity_id,outlet_id,request_id,input_digest,review_digest,rename_preview,status,created_at,expires_at)
		    VALUES (1,1,1,1,1,'33333333-3333-4333-8333-333333333333',decode(repeat('56',32),'hex'),decode(repeat('78',32),'hex'),'{}','pending',1,901)`); err != nil {
		t.Fatal(err)
	}
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	var proposal, request, digest, token string
	err := db.QueryRowContext(ctx, `SELECT p.record_id,p.request_id,encode(p.digest,'hex'),encode(t.token_hash,'hex')
		FROM mcp_wiki_proposals p JOIN mcp_wiki_proposal_tokens t ON t.record_id=p.token_record_id WHERE p.id=1 AND p.status='pending'`).
		Scan(&proposal, &request, &digest, &token)
	if err != nil || len(proposal) != 36 || proposal[14] != '8' || request != "11111111-1111-4111-8111-111111111111" ||
		digest != "4545454545454545454545454545454545454545454545454545454545454545" ||
		token != "0101010101010101010101010101010101010101010101010101010101010101" {
		t.Fatal("proposal identity or credentials changed during upgrade", err)
	}
	var freshProposal string
	if err := db.QueryRowContext(ctx, `INSERT INTO mcp_wiki_proposals
		(id,token_id,actor_id,entity_id,outlet_id,request_id,digest,title,body,status,created_at,expires_at)
		VALUES (2,1,1,1,1,'22222222-2222-4222-8222-222222222222',decode(repeat('67',32),'hex'),'New','Draft','pending',1,901)
		RETURNING record_id`).Scan(&freshProposal); err != nil || len(freshProposal) != 36 || freshProposal[14] != '7' {
		t.Fatal("new proposal did not get a UUIDv7", err)
	}
	var linked bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM mcp_pos_rename_proposals p
		JOIN mcp_proposal_sessions s ON s.record_id=p.session_record_id
		JOIN mcp_proposal_session_actions a ON a.session_record_id=s.record_id AND a.action=p.action
		WHERE s.id=1 AND p.id=1 AND a.action='pos_product_rename')`).Scan(&linked); err != nil || !linked {
		t.Fatal("upgrade lost a proposal, its session or its allowed action", err)
	}
}
