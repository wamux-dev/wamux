package media

import "testing"

func BenchmarkObjectName(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = ObjectName("11111111-2222-3333-4444-555555555555", "120363000000000001@g.us|false|5511000000001@s.whatsapp.net", "3EB0C0FFEE0123456789", ".jpg")
	}
}
