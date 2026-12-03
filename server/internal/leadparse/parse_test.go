package leadparse

import "testing"

func TestExtractPhone(t *testing.T) {
	f, ok := Extract("我的电话是13800138000，麻烦回电")
	if !ok || f.Phone != "13800138000" {
		t.Fatalf("phone extract failed: %+v ok=%v", f, ok)
	}
}

func TestExtractName(t *testing.T) {
	f, ok := Extract("我叫张三丰")
	if !ok || f.Name != "张三丰" {
		t.Fatalf("name extract failed: %+v ok=%v", f, ok)
	}
}

func TestExtractBarePhone(t *testing.T) {
	f, ok := Extract("13912345678")
	if !ok || f.Phone != "13912345678" {
		t.Fatalf("bare phone failed: %+v ok=%v", f, ok)
	}
}

func TestIgnoreNoise(t *testing.T) {
	if _, ok := Extract("你好"); ok {
		t.Fatal("noise should not create lead")
	}
}
