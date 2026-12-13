// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package store

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"veriflow/core/canonical"
	"veriflow/core/rules"
	"veriflow/core/sign"
	"veriflow/core/types"
)

// Applicant is private input. Only its HMAC-derived identifier is persisted.
type Applicant struct {
	FullName string
	Contact  string
	UniqueID string
}

type Entry struct {
	Track          string
	Attrs          map[string]any
	Owner          string
	Applicant      Applicant
	IdempotencyKey string
}

// Registration is the public receipt envelope and leaf. The browser adds its
// local secret when producing the private receipt file.
type Registration struct {
	Receipt ReceiptEnvelope `json:"receipt"`
	Leaf    types.Leaf      `json:"leaf"`
}

type ReceiptEnvelope struct {
	Payload   types.Receipt `json:"payload"`
	Signature string        `json:"signature"`
}

type preparedEntry struct {
	track       string
	attrs       map[string]any
	attrsJSON   string
	owner       []byte
	applicant   Applicant
	identity    []byte
	retryKey    []byte
	requestHMAC []byte
}

var (
	validRetryKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	encodeText    = strings.NewReplacer("\\", "\\\\", "\x00", "\\0")
	decodeText    = strings.NewReplacer("\\\\", "\\", "\\0", "\x00")
)

// Register serializes writes per selection. The database consumes a sequence
// on insert in the same transaction as the receipt and separated private row.
func (s *Store) Register(ctx context.Context, selection string, entry Entry) (Registration, error) {
	if !validID.MatchString(selection) {
		return Registration{}, problem(InvalidInput)
	}
	input, err := s.prepareEntry(selection, entry)
	if err != nil {
		return Registration{}, err
	}
	for range 3 {
		var result Registration
		err := transaction(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
			row, err := lockSelection(ctx, tx, selection, nil)
			if err != nil {
				return err
			}
			if input.retryKey != nil {
				replay, found, err := readReplay(ctx, tx, selection, input.retryKey, input.requestHMAC)
				if err != nil || found {
					result = replay
					return err
				}
			}
			result, err = s.appendEntry(ctx, tx, selection, row, input)
			return err
		})
		if err == nil {
			return result, nil
		}
		err = publicError(err)
		var issue *Error
		if !errors.As(err, &issue) || issue.Code != ticketCollision {
			return Registration{}, err
		}
	}
	return Registration{}, problem(StorageFailure)
}

func plainText(value string, limit int) bool {
	return len(value) <= limit && utf8.ValidString(value) && !strings.ContainsRune(value, 0) && strings.TrimSpace(value) != ""
}

func decodeHex(value string, bytes int) ([]byte, bool) {
	if len(value) != bytes*2 {
		return nil, false
	}
	raw, err := hex.DecodeString(value)
	return raw, err == nil && hex.EncodeToString(raw) == value
}

func (s *Store) prepareEntry(selection string, entry Entry) (preparedEntry, error) {
	owner, ownerOK := decodeHex(entry.Owner, 32)
	id := strings.TrimSpace(entry.Applicant.UniqueID)
	if !ownerOK || !validID.MatchString(entry.Track) || !plainText(id, 128) ||
		!plainText(entry.Applicant.FullName, 256) || !plainText(entry.Applicant.Contact, 256) ||
		(entry.IdempotencyKey != "" && !validRetryKey.MatchString(entry.IdempotencyKey)) {
		return preparedEntry{}, problem(InvalidInput)
	}
	attrs, err := normalizeAttrs(entry.Attrs)
	if err != nil {
		return preparedEntry{}, err
	}
	stored := make(map[string]any, len(attrs))
	for key, value := range attrs {
		if text, ok := value.(string); ok {
			value = encodeText.Replace(text)
		}
		stored[key] = value
	}
	attrsJSON, err := canonical.Marshal(stored)
	if err != nil {
		return preparedEntry{}, problem(InvalidInput)
	}
	p := preparedEntry{
		track: entry.Track, attrs: attrs, attrsJSON: string(attrsJSON), owner: owner,
		applicant: entry.Applicant, identity: s.digest("applicant-id", selection, []byte(id)),
	}
	if entry.IdempotencyKey != "" {
		raw, err := canonical.Marshal([]any{entry.Track, attrs, entry.Owner, entry.Applicant.FullName, entry.Applicant.Contact, id})
		if err != nil {
			return preparedEntry{}, problem(InvalidInput)
		}
		defer clear(raw)
		p.retryKey = s.digest("retry-key", selection, []byte(entry.IdempotencyKey))
		p.requestHMAC = s.digest("retry-request", selection, raw)
	}
	return p, nil
}

func normalizeAttrs(values map[string]any) (map[string]any, error) {
	if len(values) > rules.MaxAttributes {
		return nil, problem(InvalidInput)
	}
	for key, value := range values {
		if !validID.MatchString(key) {
			return nil, problem(InvalidInput)
		}
		switch item := value.(type) {
		case int, int64, bool:
		case string:
			if len(item) > rules.MaxEntryAttrsBytes {
				return nil, problem(InvalidInput)
			}
		default:
			return nil, problem(InvalidInput)
		}
	}
	if values == nil {
		return map[string]any{}, nil
	}
	raw, err := canonical.Marshal(values)
	if err != nil || len(raw) > rules.MaxEntryAttrsBytes {
		return nil, problem(InvalidInput)
	}
	// Use the same int64 representation as the PostgreSQL read path.
	return readAttrs(raw, false)
}

func readAttrs(raw []byte, fromDatabase bool) (map[string]any, error) {
	decoded, err := canonical.Parse(raw, false)
	if err != nil {
		return nil, problem(StorageFailure)
	}
	values, ok := decoded.(map[string]any)
	if !ok {
		return nil, problem(StorageFailure)
	}
	for key, value := range values {
		if !validID.MatchString(key) {
			return nil, problem(StorageFailure)
		}
		switch text := value.(type) {
		case bool, int64:
		case string:
			if fromDatabase {
				values[key] = decodeText.Replace(text)
			}
		default:
			return nil, problem(StorageFailure)
		}
	}
	return values, nil
}

func (s *Store) appendEntry(ctx context.Context, tx pgx.Tx, selection string, row lockedRow, input preparedEntry) (Registration, error) {
	if row.status != "open" {
		return Registration{}, problem(RegistrationClosed)
	}
	r, err := lockedRules(ctx, tx, selection, row.public)
	if err != nil {
		return Registration{}, err
	}
	now, err := databaseSecond(ctx, tx)
	if err != nil {
		return Registration{}, err
	}
	if now < r.OpensAt || now >= r.ClosesAt {
		return Registration{}, problem(RegistrationClosed)
	}
	if row.sequence > rules.MaxEntries {
		return Registration{}, problem(EntryLimit)
	}
	if err := rules.ValidateEntry(r, input.track, input.attrs); err != nil {
		return Registration{}, problem(InvalidInput)
	}
	var ticket [16]byte
	if _, err := rand.Read(ticket[:]); err != nil {
		return Registration{}, problem(StorageFailure)
	}
	leaf := types.Leaf{V: 1, Selection: selection, Ticket: hex.EncodeToString(ticket[:]), Seq: row.sequence,
		Track: input.track, Attrs: input.attrs, Owner: hex.EncodeToString(input.owner), At: now}
	hash, err := types.LeafHash(leaf)
	if err != nil {
		return Registration{}, problem(StorageFailure)
	}
	receipt := receiptFor(leaf, hash[:])
	signature, err := s.signReceipt(selection, row, receipt)
	if err != nil {
		return Registration{}, err
	}

	if _, err := tx.Exec(ctx, `INSERT INTO veriflow.registrations
		(selection_id,seq,ticket,track,attrs,owner,leaf_hash,receipt_sig,at)
		VALUES($1,$2,$3,$4,$5::jsonb,$6,$7,$8,$9)`,
		selection, leaf.Seq, ticket[:], input.track, input.attrsJSON, input.owner, hash[:], signature, now); err != nil {
		return Registration{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO veriflow.applicant_private
		(selection_id,seq,full_name,contact,id_hmac,idempotency_key,request_hmac) VALUES($1,$2,$3,$4,$5,$6,$7)`,
		selection, leaf.Seq, input.applicant.FullName, input.applicant.Contact, input.identity, input.retryKey, input.requestHMAC); err != nil {
		return Registration{}, err
	}
	return Registration{Receipt: ReceiptEnvelope{Payload: receipt, Signature: hex.EncodeToString(signature)}, Leaf: leaf}, nil
}

func (s *Store) signReceipt(selection string, row lockedRow, receipt types.Receipt) ([]byte, error) {
	private, err := s.keys.open(selection, row.sealed)
	if err != nil {
		return nil, err
	}
	defer clear(private)
	if subtle.ConstantTimeCompare(private[ed25519.SeedSize:], row.public) != 1 {
		return nil, problem(StorageFailure)
	}
	payload, err := receipt.Canonical()
	if err != nil {
		return nil, problem(StorageFailure)
	}
	signature, err := sign.Sign(sign.Receipt, private, payload)
	if err != nil {
		return nil, problem(StorageFailure)
	}
	return signature, nil
}

func receiptFor(leaf types.Leaf, hash []byte) types.Receipt {
	return types.Receipt{V: 1, Selection: leaf.Selection, Seq: leaf.Seq, Ticket: leaf.Ticket, At: leaf.At, Leaf: hex.EncodeToString(hash)}
}

func readReplay(ctx context.Context, tx pgx.Tx, selection string, key, request []byte) (Registration, bool, error) {
	var leaf types.Leaf
	var ticket, attrs, owner, hash, signature, stored []byte
	err := tx.QueryRow(ctx, `SELECT r.seq,r.ticket,r.track,r.attrs,r.owner,r.at,r.leaf_hash,r.receipt_sig,p.request_hmac
		FROM veriflow.applicant_private AS p JOIN veriflow.registrations AS r USING(selection_id,seq)
		WHERE p.selection_id=$1 AND p.idempotency_key=$2`, selection, key).
		Scan(&leaf.Seq, &ticket, &leaf.Track, &attrs, &owner, &leaf.At, &hash, &signature, &stored)
	if errors.Is(err, pgx.ErrNoRows) {
		return Registration{}, false, nil
	}
	if err != nil {
		return Registration{}, false, err
	}
	if !hmac.Equal(stored, request) {
		return Registration{}, true, problem(IdempotencyConflict)
	}
	leaf.V, leaf.Selection, leaf.Ticket, leaf.Owner = 1, selection, hex.EncodeToString(ticket), hex.EncodeToString(owner)
	leaf.Attrs, err = readAttrs(attrs, true)
	if err != nil {
		return Registration{}, true, err
	}
	result := Registration{Receipt: ReceiptEnvelope{Payload: receiptFor(leaf, hash), Signature: hex.EncodeToString(signature)}, Leaf: leaf}
	return result, true, nil
}
