package deej

import (
	"strings"
	"testing"
)

func TestFilterOutputsOnLoad(t *testing.T) {
	list := []OutputConfig{
		{Slider: 0, Type: outputTypeHTTP, URL: "http://x/{value}"},
		{Slider: 1, Type: outputTypeHTTP, URL: "ftp://bad"},
		{Slider: 2, Type: outputTypeMQTT, Broker: "h:1883", Topic: "a/+"},
		{Slider: 3, Type: outputTypeMQTT, Broker: "h:1883", Topic: strings.Repeat("a", 65536)},
		{Slider: 4, Type: outputTypeOSC, Host: "h:9000", Address: "/a"},
	}
	var warns int
	got := filterOutputsOnLoad(list, func(string, ...interface{}) { warns++ })
	if len(got) != 2 || got[0].Slider != 0 || got[1].Slider != 4 {
		t.Fatalf("got %+v", got)
	}
	if warns != 3 {
		t.Fatalf("want one warning per dropped entry, got %d", warns)
	}
	if got[0].Method != "GET" {
		t.Fatalf("not cleaned: %+v", got[0])
	}
}

func TestMQTTTopicTooLong(t *testing.T) {
	long := strings.Repeat("a", 65536)
	if pkt, err := encodeMQTTPublish(long, []byte("1"), false); err == nil || pkt != nil {
		t.Fatal("expected an error for a topic over 65535 bytes")
	}
	if _, err := encodeMQTTPublish(long[:65535], []byte("1"), false); err != nil {
		t.Fatal(err)
	}
	ec := &EditableConfig{Sliders: [][]string{{"master"}}, Outputs: []OutputConfig{{Slider: 0, Type: outputTypeMQTT, Broker: "h:1883", Topic: long}}}
	if validateOutputs(ec) == nil {
		t.Fatal("validation accepted a long topic")
	}
}
