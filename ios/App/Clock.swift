import Darwin

/// Apple's systems give times on a clock that stands still while the device sleeps, and the program reads one
/// that does not.
enum Clock {
    private static let base: (UInt64, UInt64) = {
        var t = mach_timebase_info_data_t()
        mach_timebase_info(&t)
        return (UInt64(t.numer), UInt64(t.denom))
    }()

    /// What is between the two now, in nanoseconds. It changes only when the device sleeps.
    static var ahead: Int64 { igor_now() - Int64(clock_gettime_nsec_np(CLOCK_UPTIME_RAW)) }

    static func of(seconds: Double) -> Int64 { Int64(seconds * 1e9) + ahead }

    /// The time of a sound's stamp. It asks the system for nothing, so the threads of the sound may call it.
    static func of(host: UInt64, ahead: Int64) -> Int64 {
        let (n, d) = base
        return Int64(host / d * n + host % d * n / d) + ahead
    }
}
