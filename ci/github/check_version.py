#!/usr/bin/python

# Check that the content of the VERSION file matches a tag name.
# For example, tag `v0.6.2` requires VERSION to be `0.6.2`.

import sys

from os import path

def main():
  # Validate arguments
  if len(sys.argv) != 2:
    print("Usage: python check_version.py <tag_name>")
    print("Missing tag name. Please specify a tag name such as 'v0.6.2'.")
    sys.exit(1)
  tag_name = sys.argv[1]

  if not tag_name.startswith("v"):
    print("Invalid tag name '" + tag_name + "'. Expected format is v[MAJOR].[MINOR].[PATCH].")
    sys.exit(1)
  expected = tag_name[1:]

  # The VERSION file is at the root of the repository
  root_dir = path.dirname(path.dirname(path.dirname(path.abspath(__file__))))
  version_path = path.join(root_dir, "VERSION")
  if not path.isfile(version_path):
    print("File not found: " + version_path)
    sys.exit(1)

  # Compare bytes: whitespace or a trailing newline in VERSION is also an error
  # because the file is embedded as is in the application.
  with open(version_path, "rb") as version_file:
    actual = version_file.read()

  if actual != expected.encode("utf-8"):
    # '::error' creates an annotation on GitHub Actions. repr() makes whitespace and newlines visible.
    print("::error file=VERSION::VERSION file must be exactly " + repr(expected) + " to match tag '" + tag_name + "'. Found " + repr(actual.decode("utf-8", "backslashreplace")) + ".")
    sys.exit(1)

  print("VERSION file matches tag '" + tag_name + "'.")

if __name__ == "__main__":
  main()
