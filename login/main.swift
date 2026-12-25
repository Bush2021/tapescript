import Foundation
import ServiceManagement
// Times SMAppService.mainApp.status, called on the main thread.
setvbuf(stdout, nil, _IONBF, 0)
print("bundle", Bundle.main.bundleIdentifier ?? "none", "args", CommandLine.arguments.dropFirst())
let start = Date()
DispatchQueue.global().asyncAfter(deadline: .now() + 45) { print("still blocked after 45 s"); exit(3) }
let s = SMAppService.mainApp.status
print(String(format: "status %d after %.3f s", s.rawValue, Date().timeIntervalSince(start)))
