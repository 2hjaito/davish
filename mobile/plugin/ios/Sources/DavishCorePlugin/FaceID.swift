import Foundation
import LocalAuthentication
import Mobilecore

/// Face ID or Touch ID for the app lock. authenticate blocks the core's
/// thread until the person passes or cancels.
final class FaceID: NSObject, MobilecoreBiometricProtocol {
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
            throw NSError(domain: "app.davish.biometric", code: 1, userInfo: [NSLocalizedDescriptionKey: "biometric failed"])
        }
    }
}
