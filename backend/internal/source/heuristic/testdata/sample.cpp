#pragma once
#include <string>

namespace trim {

/// Applies trimming rules.
class Engine : public Base {
public:
    Engine(int depth) : depth_(depth) {}
    ~Engine();

    /// Applies once.
    std::string apply(const std::string &in) const {
        return in;
    }
    std::string apply(const std::string &in, int n) const;

    template <typename T>
    T get() const { return T(); }

    bool operator==(const Engine &o) const { return depth_ == o.depth_; }

private:
    int depth_;
};

struct Pair { int a; int b; };

enum class Mode : int { Fast, Slow };

using Handler = void (*)(int);

}  // namespace trim

std::string trim::Engine::apply(const std::string &in, int n) const {
    return in.substr(n);
}

int main(int argc, char **argv) {
    auto s = R"x(} { )x";
    return 0;
}
