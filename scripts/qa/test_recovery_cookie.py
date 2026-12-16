"""Check the recovery rehearsal rejects a missing or broadly scoped cookie."""
from http.cookies import SimpleCookie
import unittest

from private_restore import Rejected, check_recovery_cookie


class RecoveryCookieTests(unittest.TestCase):
    def test_recovery_scope(self):
        valid = "__Secure-gomar_admin=fixture; Secure; HttpOnly; Path=/admin/; SameSite=Strict"
        check_recovery_cookie(SimpleCookie(valid))
        for attribute in ("Secure", "HttpOnly", "Path=/admin/", "SameSite=Strict"):
            with self.subTest(attribute=attribute), self.assertRaises(Rejected):
                check_recovery_cookie(SimpleCookie(valid.replace("; " + attribute, "")))
        with self.assertRaises(Rejected):
            check_recovery_cookie(SimpleCookie(valid.replace("/admin/", "/")))
        with self.assertRaises(Rejected):
            check_recovery_cookie(SimpleCookie())


if __name__ == "__main__":
    unittest.main()
