package channel

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"payment-gateway/go-iso20022"
	"payment-gateway/liquidity-service/internal/engine"
)

var ctx = context.Background()

func TestDirectory(t *testing.T) {
	root := t.TempDir()
	d, err := NewDirectory(root)
	require.NoError(t, err)
	f := engine.File{Name: "a.xml", Data: []byte("1")}
	require.NoError(t, d.Send(ctx, f))
	require.NoError(t, d.Send(ctx, f), "the same file again")
	require.Error(t, d.Send(ctx, engine.File{Name: "a.xml", Data: []byte("2")}), "never another content under one name")
	got, err := os.ReadFile(filepath.Join(root, "outbox", "a.xml"))
	require.NoError(t, err)
	require.Equal(t, "1", string(got))
	entries, _ := os.ReadDir(filepath.Join(root, "outbox"))
	require.Len(t, entries, 1, "nothing half written is left")

	in := func(name string) {
		require.NoError(t, os.WriteFile(filepath.Join(root, "inbox", name), []byte(name), 0o600))
	}
	in("b.xml")
	in("a.xml")
	in(".c.xml.part")
	list, err := d.Receive(ctx)
	require.NoError(t, err)
	require.Empty(t, list, "the bank may still be writing")
	d.now = func() time.Time { return time.Now().Add(time.Minute) }
	list, err = d.Receive(ctx)
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.Equal(t, "a.xml", list[0].Name)
	require.NoError(t, d.Done(ctx, "a.xml"))
	require.NoError(t, d.Done(ctx, "a.xml"))
	require.FileExists(t, filepath.Join(root, "processed", "a.xml"))

	for _, name := range []string{"", "../x", "a/b", ".x"} {
		require.Error(t, d.Send(ctx, engine.File{Name: name}), name)
		require.Error(t, d.Done(ctx, name), name)
	}
	_, err = NewDirectory(filepath.Join(root, "outbox", "a.xml"))
	require.Error(t, err, "a folder that cannot be used is refused at the start")
}

// The simulated bank speaks the same messages as a real one.
func TestSimulator(t *testing.T) {
	s := NewSimulator(func(context.Context, string) (string, string, error) { return "1000.00", "KES", nil }, "13")
	send := func(id string, amount int64) {
		x := iso20022.Transfer{
			Kind: iso20022.BankTransfer, MessageID: id, EndToEndID: "e" + id, UETR: "6f1c2a1e-8d4b-4f7a-9c1e-2b5d7a9e0f13", CreatedAt: time.Now(), SettleOn: time.Now(), Amount: amount, Currency: "ETB",
			Debtor: iso20022.Party{Name: "A", BIC: "TESTKEXX", Account: "1", Country: "KE"}, Creditor: iso20022.Party{Name: "B", BIC: "TESTETXX", Account: "2", Country: "ET"},
		}
		data, err := x.Build()
		require.NoError(t, err)
		require.NoError(t, s.Send(ctx, engine.File{Name: id, Data: data}))
		require.NoError(t, s.Send(ctx, engine.File{Name: id, Data: data}), "twice is once")
	}
	send("ok", 120000)
	files, _ := s.Receive(ctx)
	require.Len(t, files, 2)
	entries, err := iso20022.ParseEntries(files[0].Data)
	require.NoError(t, err)
	require.Equal(t, []any{int64(100000), "KES", "eok", false, true}, []any{entries[0].Amount, entries[0].Currency, entries[0].EndToEndID, entries[0].Credit, entries[0].Booked})
	st, err := iso20022.ParseStatus(files[1].Data)
	require.NoError(t, err)
	require.Equal(t, iso20022.TransferStatus{MessageID: "ok", EndToEndID: "eok", Code: iso20022.Completed}, st[0])
	for _, f := range files {
		require.NoError(t, s.Done(ctx, f.Name))
	}

	send("no", 125013)
	files, _ = s.Receive(ctx)
	require.Len(t, files, 1)
	st, err = iso20022.ParseStatus(files[0].Data)
	require.NoError(t, err)
	require.Equal(t, iso20022.Rejected, st[0].Code)
}
