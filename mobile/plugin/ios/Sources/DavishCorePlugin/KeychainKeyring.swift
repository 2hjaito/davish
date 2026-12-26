import Foundation
import Mobilecore
import Security

/// The core's keychain on iOS: one generic password per secret, readable
/// only while the phone is unlocked and never synced to iCloud or moved to
/// another phone by a backup (ThisDeviceOnly).
final class KeychainKeyring: NSObject, MobilecoreKeyringProtocol {
    private func query(_ service: String?, _ user: String?) -> [String: Any] {
        [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: "app.davish/" + (service ?? ""),
            kSecAttrAccount as String: user ?? "",
        ]
    }

    func set(_ service: String?, user: String?, secret: String?) throws {
        SecItemDelete(query(service, user) as CFDictionary)
        var item = query(service, user)
        item[kSecValueData as String] = Data((secret ?? "").utf8)
        item[kSecAttrAccessible as String] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
        let status = SecItemAdd(item as CFDictionary, nil)
        if status != errSecSuccess {
            throw Self.failure("keychain: cannot save (\(status))")
        }
    }

    func get(_ service: String?, user: String?) throws -> String {
        var q = query(service, user)
        q[kSecReturnData as String] = true
        q[kSecMatchLimit as String] = kSecMatchLimitOne
        var out: CFTypeRef?
        let status = SecItemCopyMatching(q as CFDictionary, &out)
        if status == errSecItemNotFound {
            throw Self.failure(MobilecoreKeyringNotFound)
        }
        guard status == errSecSuccess, let data = out as? Data, let text = String(data: data, encoding: .utf8) else {
            throw Self.failure("keychain: cannot read (\(status))")
        }
        return text
    }

    func delete(_ service: String?, user: String?) throws {
        let status = SecItemDelete(query(service, user) as CFDictionary)
        if status == errSecItemNotFound {
            throw Self.failure(MobilecoreKeyringNotFound)
        }
        if status != errSecSuccess {
            throw Self.failure("keychain: cannot delete (\(status))")
        }
    }

    /// The core reads only the message; never the secret.
    private static func failure(_ message: String) -> NSError {
        NSError(domain: "app.davish.keyring", code: 1, userInfo: [NSLocalizedDescriptionKey: message])
    }
}
