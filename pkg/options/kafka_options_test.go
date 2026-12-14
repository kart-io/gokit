package options

import (
	"testing"

	"github.com/spf13/pflag"
)

func TestKafkaOptionsAddFlagsRequiredAcks(t *testing.T) {
	opts := NewKafkaOptions()
	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	opts.AddFlags(fs, "kafka")

	if fs.Lookup("kafka.writer.required-acks") == nil {
		t.Fatal("expected flag kafka.writer.required-acks to be registered")
	}
	if fs.Lookup("kafka.required-acks") != nil {
		t.Fatal("unexpected flag kafka.required-acks (should be under the writer prefix)")
	}
}
