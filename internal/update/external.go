package update

// UpdatesManagedExternally is set at build time for packaged builds whose
// updates are owned by the package manager. Its value is the command users
// should run to update, for example:
//
//	-X github.com/allisonhere/tidemail/internal/update.UpdatesManagedExternally='sudo apt upgrade tidemail'
//
// An empty value leaves updates to the in-app GitHub updater.
var UpdatesManagedExternally = ""

// UpdatesManagedByPackageManager reports whether this build's updates belong to
// a package manager instead of the in-app updater.
func UpdatesManagedByPackageManager() bool {
	return UpdatesManagedExternally != ""
}

// PackageManagerUpdateCommand is the command that updates this packaged build.
func PackageManagerUpdateCommand() string {
	return UpdatesManagedExternally
}
