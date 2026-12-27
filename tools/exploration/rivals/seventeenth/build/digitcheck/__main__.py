if __package__:
    from .reference import selfcheck
else:
    from reference import selfcheck

if __name__ == "__main__":
    print("PASS digitcheck", selfcheck())
