import Foundation
import LocalAuthentication
import Mobilecore
import Security

/// Face ID or Touch ID for the app lock. authenticate blocks the core's
/// thread until the person passes or cancels.
///
/// It also keeps the lock's data key in a Keychain item only Face ID reads
/// back (ADR 0055), so the lock opens with Face ID after iOS closed the app:
/// biometryCurrentSet (a newly enrolled face drops it), this device only,
/// and only while the phone has a passcode.
final class FaceID: NSObject, MobilecoreBiometricProtocol {
    private static let item: [String: Any] = [
        kSecClass as String: kSecClassGenericPassword,
        kSecAttrService as String: "app.davish/app-lock-biometric",
        kSecAttrAccount as String: "data-key",
    ]

    func available() -> Bool {
        LAContext().canEvaluatePolicy(.deviceOwnerAuthenticationWithBiometrics, error: nil)
    }

    func authenticate(_ reason: String?) throws {
        let done = DispatchSemaphore(value: 0)
        var passed = false
        LAContext().evaluatePolicy(.deviceOwnerAuthenticationWithBiometrics, localizedReason: reason ?? "Davish") { ok, _ in
            passed = ok
            done.signal()
        }
        done.wait()
        if !passed {
            throw Self.failure("biometric failed")
        }
    }

    func hasKey() -> Bool {
        // Asks no one: an item that would need Face ID answers with an
        // error (interaction not allowed, or an authentication failure on
        // some iOS versions) rather than "there". Only "not found" means
        // no key; the core trusts its own record of the key first anyway.
        let ctx = LAContext()
        ctx.interactionNotAllowed = true
        var q = Self.item
        q[kSecUseAuthenticationContext as String] = ctx
        q[kSecMatchLimit as String] = kSecMatchLimitOne
        let status = SecItemCopyMatching(q as CFDictionary, nil)
        return status != errSecItemNotFound
    }

    func saveKey(_ keyBase64: String?) throws {
        SecItemDelete(Self.item as CFDictionary)
        var cfErr: Unmanaged<CFError>?
        guard let access = SecAccessControlCreateWithFlags(
            nil, kSecAttrAccessibleWhenPasscodeSetThisDeviceOnly, .biometryCurrentSet, &cfErr
        ) else {
            throw Self.failure("vault: no access control")
        }
        var add = Self.item
        add[kSecValueData as String] = Data((keyBase64 ?? "").utf8)
        add[kSecAttrAccessControl as String] = access
        let status = SecItemAdd(add as CFDictionary, nil)
        if status != errSecSuccess {
            throw Self.failure("vault: cannot save (\(status))")
        }
    }

    // gomobile hands (string, error) to Swift with an error pointer.
    func loadKey(_ reason: String?, error: NSErrorPointer) -> String {
        let ctx = LAContext()
        ctx.localizedReason = reason ?? "Davish"
        var q = Self.item
        q[kSecReturnData as String] = true
        q[kSecMatchLimit as String] = kSecMatchLimitOne
        q[kSecUseAuthenticationContext as String] = ctx
        var out: CFTypeRef?
        let status = SecItemCopyMatching(q as CFDictionary, &out)
        if status == errSecItemNotFound || status == errSecInvalidData {
            error?.pointee = Self.failure(MobilecoreVaultKeyGone)
            return ""
        }
        guard status == errSecSuccess, let data = out as? Data, let text = String(data: data, encoding: .utf8) else {
            error?.pointee = Self.failure("vault: not read (\(status))")
            return ""
        }
        return text
    }

    func deleteKey() throws {
        let status = SecItemDelete(Self.item as CFDictionary)
        if status != errSecSuccess && status != errSecItemNotFound {
            throw Self.failure("vault: cannot remove (\(status))")
        }
    }

    private static func failure(_ message: String) -> NSError {
        NSError(domain: "app.davish.biometric", code: 1, userInfo: [NSLocalizedDescriptionKey: message])
    }
}
