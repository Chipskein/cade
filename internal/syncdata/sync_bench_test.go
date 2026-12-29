package syncdata_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/storage/sqlitestore"
	"github.com/chipskein/cade/internal/syncdata"
	"github.com/chipskein/cade/internal/testcheck"
)

const (
	benchEvents     = 10_000
	benchDimensions = 768
)

var benchWords = strings.Fields(`deploy cache redis login timeout pedido cliente relatório sincronização transportadora
	cep erro corrige ajusta refatora teste revisão reunião contrato tarefa banco query índice painel api`)

// BenchmarkSync measures what crosses and how long the import takes, per ten
// thousand events, with the vectors and without them (#124).
func BenchmarkSync(b *testing.B) {
	sender := benchStore(b, "sender")
	seed(b, sender)
	for _, vectors := range []bool{true, false} {
		b.Run(fmt.Sprintf("vectors=%v", vectors), func(b *testing.B) {
			for range b.N {
				b.StopTimer()
				crossed := encode(b, sender, vectors)
				receiver := benchStore(b, "receiver")
				b.ReportMetric(float64(crossed.Len())/(1<<20), "MB-sent")
				b.StartTimer()
				receiveAll(b, receiver, crossed)
			}
		})
	}
}

func benchStore(b *testing.B, name string) *sqlitestore.Store {
	b.Helper()
	store, err := sqlitestore.Open(ctx, filepath.Join(b.TempDir(), name+".db"))
	testcheck.NoError(b, err)
	b.Cleanup(func() { store.Close() })
	return store
}

func seed(b *testing.B, store *sqlitestore.Store) {
	b.Helper()
	random := rand.New(rand.NewSource(1))
	batch, err := store.BeginBatch(ctx)
	testcheck.NoError(b, err)
	for i := range benchEvents {
		words := make([]string, 20+random.Intn(20))
		for j := range words {
			words[j] = benchWords[random.Intn(len(benchWords))]
		}
		ev := message(fmt.Sprintf("m%d", i), strings.Join(words, " "), 1)
		vector := make([]float32, benchDimensions)
		for j := range vector {
			vector[j] = float32(random.NormFloat64())
		}
		_, err := batch.SaveEvent(ctx, ev, []storage.Chunk{{End: len(ev.Content), Vector: vector}})
		testcheck.NoError(b, err)
	}
	testcheck.NoError(b, batch.Commit())
}

func encode(b *testing.B, store *sqlitestore.Store, vectors bool) *bytes.Buffer {
	b.Helper()
	var crossed bytes.Buffer
	writer, err := syncdata.NewWriter(&crossed)
	testcheck.NoError(b, err)
	sender := syncdata.Sender{Store: store, Self: event.Computer{ID: "sender"}, To: "receiver", Sources: []event.Source{event.SourceTeams}}
	_, err = sender.Send(ctx, nil, func(message syncdata.Message) error {
		if message.Event != nil && !vectors {
			message.Event.Chunks = nil
		}
		return writer.Write(message)
	})
	testcheck.NoError(b, errors.Join(err, writer.Close()))
	return &crossed
}

func receiveAll(b *testing.B, store *sqlitestore.Store, crossed io.Reader) {
	b.Helper()
	reader, err := syncdata.NewReader(crossed)
	testcheck.NoError(b, err)
	defer reader.Close()
	importer := syncdata.Importer{Store: store, Self: "receiver", From: "sender", Redact: true, KeepVectors: true}
	report, err := importer.Import(ctx, reader.Read)
	testcheck.NoError(b, err)
	if report.Stored != benchEvents {
		b.Fatalf("expected %d events stored, got %+v", benchEvents, report)
	}
}
