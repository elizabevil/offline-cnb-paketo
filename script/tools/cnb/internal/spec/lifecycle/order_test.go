package lifecycle

import "testing"

const orderSample = `
[[order]]
  [[order.group]]
  id = "paketo-buildpacks/go"

  [[order.group]]
  id = "paketo-buildpacks/go-build"

[[order]]
  [[order.group]]
  id = "paketo-buildpacks/nodejs"
`

func TestParseOrder(t *testing.T) {
	doc, err := ParseOrder([]byte(orderSample))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Order) != 2 || len(doc.Order[0].Group) != 2 {
		t.Fatalf("解析结果不符: %+v", doc)
	}
}

func TestFilterOrder(t *testing.T) {
	doc, _ := ParseOrder([]byte(orderSample))
	kept := doc.Filter("buildpack go 0.0.0", map[string]string{"go": "paketo-buildpacks/go"})
	if len(kept.Order) != 1 || kept.Order[0].Group[0].ID != "paketo-buildpacks/go" {
		t.Fatalf("过滤结果不符: %+v", kept)
	}
	if all := doc.Filter("", nil); len(all.Order) != 2 {
		t.Fatal("空 required 应原样返回")
	}
}

func TestFilterWithAlias(t *testing.T) {
	doc, _ := ParseOrder([]byte(orderSample))
	kept := doc.Filter("buildpack bk-buildpack-go 1.0", map[string]string{"bk-buildpack-go": "paketo-buildpacks/go"})
	if len(kept.Order) != 1 {
		t.Fatalf("别名未命中: %+v", kept)
	}
}

func TestEncodeRoundTrip(t *testing.T) {
	doc, _ := ParseOrder([]byte(orderSample))
	data, err := doc.Encode()
	if err != nil {
		t.Fatal(err)
	}
	again, err := ParseOrder(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Order) != len(doc.Order) {
		t.Fatalf("round-trip 丢块: %d != %d", len(again.Order), len(doc.Order))
	}
}

func TestFilterRequiresExactID(t *testing.T) {
	doc, _ := ParseOrder([]byte(orderSample))
	// id 是精确字符串：下划线写法与大小写变化都不算同一个 buildpack。
	for _, required := range []string{
		"buildpack paketo-buildpacks_go 0.0.0",
		"buildpack PAKETO-BUILDPACKS/GO 0.0.0",
	} {
		if kept := doc.Filter(required, nil); len(kept.Order) != 0 {
			t.Errorf("Filter(%q) 命中 %d 个 order 块，want 0", required, len(kept.Order))
		}
	}
	// 直接给完整 id 时不需要 aliases。
	if kept := doc.Filter("buildpack paketo-buildpacks/go 0.0.0", nil); len(kept.Order) != 1 {
		t.Errorf("完整 id 精确匹配失败: %+v", kept)
	}
}
