//go:build !station_only

package yandex

import (
	"bytes"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
)

func TestPrepareProfilesRewritesAllTokensAndPUID(t *testing.T) {
	oldToken := "y0_old_foreign_token_0123456789"
	newToken := "y0_new_active_token_9876543210"
	oldPUID := "1860899875"
	newPUID := "9988776655"

	authBlock := append(fieldBytes(1, []byte(oldToken)), fieldBytes(2, []byte(oldPUID))...)

	syncHeader := append(fieldBytes(1, []byte("old-sync")), fieldBytes(8, []byte("old-uuid"))...)
	syncBody := append(fieldBytes(1, []byte(oldToken)), fieldBytes(8, authBlock)...)
	syncFrame := append([]byte("AAPI"), fieldBytes(1, append(fieldBytes(1, syncHeader), fieldBytes(5, syncBody)...))...)

	phoneAcc := append(fieldBytes(5, []byte(oldPUID)), protowire.AppendVarint(protowire.AppendTag(nil, 6, protowire.VarintType), 2)...)
	phoneState := fieldBytes(5, phoneAcc)
	phoneCapBody := fieldBytes(3, phoneState)
	phoneCapEntry := append(fieldBytes(1, phoneCapBody), protowire.AppendVarint(protowire.AppendTag(nil, 2, protowire.VarintType), 33)...)
	otherCapEntry := append(fieldBytes(1, []byte("other")), protowire.AppendVarint(protowire.AppendTag(nil, 2, protowire.VarintType), 43)...)
	endpoint := append(fieldBytes(5, otherCapEntry), fieldBytes(5, phoneCapEntry)...)
	envState := fieldBytes(3, endpoint)

	reqHeader := append(fieldBytes(1, []byte("old-req")), fieldBytes(8, []byte("old-uuid2"))...)
	reqMeta := fieldBytes(1, []byte("old-call-id"))
	reqClient := append(fieldBytes(8, []byte("2026-01-01T00:00:00Z")), fieldBytes(9, []byte("Asia/Barnaul"))...)
	reqOpts := append(fieldBytes(1, []byte(oldToken)), fieldBytes(28, authBlock)...)
	reqPayload := append(fieldBytes(1, []byte("old-event")), fieldBytes(5, reqOpts)...)
	reqPayload = append(reqPayload, fieldBytes(19, envState)...)
	reqInner := append(fieldBytes(1, reqMeta), fieldBytes(2, reqClient)...)
	reqInner = append(reqInner, fieldBytes(3, reqPayload)...)
	reqFrame := append([]byte("AAPI"), fieldBytes(1, append(fieldBytes(1, reqHeader), fieldBytes(2, reqInner)...))...)

	syncOut, reqOut, err := prepareProfiles(CloudConfig{
		Sync:    syncFrame,
		Request: reqFrame,
		Speaker: "Станция 2",
	}, newToken, newPUID, "22091571", "11111111-1111-4111-8111-111111111111", "sync-id", "text-id")
	if err != nil {
		t.Fatalf("prepareProfiles: %v", err)
	}
	if bytes.Contains(syncOut, []byte(oldToken)) || bytes.Contains(syncOut, []byte(oldPUID)) {
		t.Fatalf("sync still contains old token or PUID")
	}
	if bytes.Contains(reqOut, []byte(oldToken)) || bytes.Contains(reqOut, []byte(oldPUID)) {
		t.Fatalf("request still contains old token or PUID")
	}
	if bytes.Count(syncOut, []byte(newToken)) != 2 {
		t.Fatalf("expected new token twice in sync (1.5.1 and 1.5.8.1), got %d", bytes.Count(syncOut, []byte(newToken)))
	}
	if bytes.Count(reqOut, []byte(newToken)) != 2 {
		t.Fatalf("expected new token twice in request (1.2.3.5.1 and 1.2.3.5.28.1), got %d", bytes.Count(reqOut, []byte(newToken)))
	}
	if bytes.Count(syncOut, []byte(newPUID)) != 1 {
		t.Fatalf("expected new PUID once in sync (1.5.8.2), got %d", bytes.Count(syncOut, []byte(newPUID)))
	}
	if bytes.Count(reqOut, []byte(newPUID)) != 2 {
		t.Fatalf("expected new PUID twice in request (1.2.3.5.28.2 and TPhoneCallsCapability), got %d", bytes.Count(reqOut, []byte(newPUID)))
	}
	if !bytes.Contains(reqOut, []byte("Позвони на колонку Станция 2")) {
		t.Fatalf("request missing speaker call phrase")
	}
}

func TestPrepareProfilesMinimalFrames(t *testing.T) {
	syncHeader := append(fieldBytes(1, []byte("s")), fieldBytes(8, []byte("u"))...)
	syncFrame := append([]byte("AAPI"), fieldBytes(1, append(fieldBytes(1, syncHeader), fieldBytes(5, fieldBytes(1, []byte("old")))...))...)

	reqHeader := append(fieldBytes(1, []byte("r")), fieldBytes(8, []byte("u"))...)
	reqInner := append(fieldBytes(1, fieldBytes(1, []byte("c"))), fieldBytes(2, fieldBytes(8, []byte("t")))...)
	reqInner = append(reqInner, fieldBytes(3, fieldBytes(1, []byte("e")))...)
	reqFrame := append([]byte("AAPI"), fieldBytes(1, append(fieldBytes(1, reqHeader), fieldBytes(2, reqInner)...))...)

	if _, _, err := prepareProfiles(CloudConfig{Sync: syncFrame, Request: reqFrame}, "tok-12345678901234567890", "", "22091571", "11111111-1111-4111-8111-111111111111", "s2", "t2"); err != nil {
		t.Fatalf("minimal prepareProfiles failed: %v", err)
	}
}

func TestExtractResponseText(t *testing.T) {
	card := append(fieldBytes(1, []byte("simple_text")), fieldBytes(2, []byte("У вас 2 станции. Уточните название колонки."))...)
	resp := fieldBytes(1, card)
	got := extractResponseText(resp)
	want := "У вас 2 станции. Уточните название колонки."
	if got != want {
		t.Fatalf("extractResponseText() = %q, want %q", got, want)
	}
}
