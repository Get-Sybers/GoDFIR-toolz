# The images this repository builds, one target each. BalrogsGate's container
# gate builds and scans every target of the default group, and
# release.yml releases one of them by name. An image's version is
# GODFIR_RELEASE in its Dockerfile and is not repeated here; images.yml is the
# inventory the consumers read, with the release and digest of each.
#
#   docker buildx bake --print          what would be built
#   docker buildx bake --load zeek      build one image locally
variable "GITHUB_SHA" {
  default = "unknown"
}

group "default" {
  targets = [
    "signatures",
    "byakugan",
    "zeek",
    "anamnesis",
    "plaso",
    "gowindowlicker",
    "godaemonhunter",
    "gomount",
    "slopmop",
  ]
}

# What every image is built with: the commit goes into its revision label.
target "_image" {
  args = {
    GODFIR_REVISION = GITHUB_SHA
  }
}

target "signatures" {
  inherits   = ["_image"]
  dockerfile = "signatures/Dockerfile"
}

target "byakugan" {
  inherits   = ["_image"]
  dockerfile = "byakugan/Dockerfile"
}

target "zeek" {
  inherits   = ["_image"]
  dockerfile = "zeek/Dockerfile"
}

target "anamnesis" {
  inherits   = ["_image"]
  dockerfile = "anamnesis/Dockerfile"
}

target "plaso" {
  inherits   = ["_image"]
  dockerfile = "plaso/Dockerfile"
}

target "gowindowlicker" {
  inherits   = ["_image"]
  dockerfile = "gowindowlicker/Dockerfile"
}

target "godaemonhunter" {
  inherits   = ["_image"]
  dockerfile = "godaemonhunter/Dockerfile"
}

# The two images whose context is their own directory (images.yml says so too).
target "gomount" {
  inherits = ["_image"]
  context  = "gomount"
}

target "slopmop" {
  inherits = ["_image"]
  context  = "slopmop"
}
