package auth

import "testing"

func TestHashVerify(t *testing.T) {
	h, err := Hash("password123")
	if err != nil {
		t.Fatal(err)
	}
	if !Verify(h, "password123") {
		t.Fatal("password benar harus lolos")
	}
	if Verify(h, "salah") {
		t.Fatal("password salah harus gagal")
	}
	h2, _ := Hash("password123")
	if h == h2 {
		t.Fatal("salt harus acak: dua hash password sama wajib beda")
	}
	if Verify("bukan-phc", "password123") {
		t.Fatal("format hash invalid harus gagal")
	}
}
