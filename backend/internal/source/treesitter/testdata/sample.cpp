#include <string>

namespace trim {

/// The largest trim.
constexpr int kMaxTrim = 64;

/// A trim engine.
class Engine : public Base {
public:
    /// Makes an engine.
    explicit Engine(int level);

    /// Applies a trim by amount.
    int apply(int amount) const;

    /// Applies a named trim.
    int apply(const std::string& name) const { return 0; }

    int level;

private:
    void reset();
    int cache_[8];
};

struct Point {
    double x;
    double y;
};

enum class Mode { Fast, Slow };

using Level = int;

template <typename T>
T identity(T value) {
    return value;
}

}  // namespace trim

/// Out-of-line definition.
int trim::Engine::apply(int amount) const {
    return level + amount;
}

namespace {
void hidden() {}
}  // namespace
