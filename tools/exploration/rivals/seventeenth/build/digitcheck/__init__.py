"""Independent capacity oracle. Run python3 path/to/digitcheck to self-test."""

if __package__:
    from .solver import solve
    from .reference import brute_force, compare, selfcheck
else:
    from solver import solve
    from reference import brute_force, compare, selfcheck

__all__ = ["solve", "brute_force", "compare", "selfcheck"]
