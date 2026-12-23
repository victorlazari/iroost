use AppleScript version "2.4"
use framework "Foundation"
use framework "AppKit"
use scripting additions

property idles : 0

on run
	set nc to current application's NSUserNotificationCenter's defaultUserNotificationCenter()
	nc's setDelegate:me
	set args to (current application's NSProcessInfo's processInfo()'s arguments()) as list
	if (count of args) < 2 or item 2 of args is not "post" then return
	set input to current application's NSFileHandle's fileHandleWithStandardInput()'s readDataToEndOfFile()
	set req to current application's NSJSONSerialization's JSONObjectWithData:input options:0 |error|:(missing value)
	if req is missing value then
		set idles to 99
		return
	end if
	set n to current application's NSUserNotification's alloc()'s init()
	n's setTitle:(req's objectForKey:"title")
	n's setSubtitle:(req's objectForKey:"subtitle")
	n's setInformativeText:(req's objectForKey:"body")
	n's setIdentifier:(req's objectForKey:"id")
	set click to req's objectForKey:"click"
	if click is not missing value then n's setUserInfo:click
	-- A repeat under the same identifier would replace the old one in silence, with no new banner: remove it first.
	set wanted to n's identifier()
	if wanted is not missing value then
		repeat with old in ((nc's deliveredNotifications()) as list)
			set known to old's identifier()
			if known is not missing value then
				if (known's isEqualToString:wanted) as boolean then (nc's removeDeliveredNotification:old)
			end if
		end repeat
	end if
	nc's deliverNotification:n
end run

on idle
	set idles to idles + 1
	if idles ≥ 5 then quit
	return 1
end idle

on userNotificationCenter:nc shouldPresentNotification:n
	return true
end userNotificationCenter:shouldPresentNotification:

on userNotificationCenter:nc didDeliverNotification:n
	set idles to 99
	quit
end userNotificationCenter:didDeliverNotification:

on userNotificationCenter:nc didActivateNotification:n
	set click to n's userInfo()
	nc's removeDeliveredNotification:n
	if click is not missing value then
		set argv to click's objectForKey:"argv"
		if argv is not missing value and (argv's |count|()) > 0 then
			set env to current application's NSMutableDictionary's dictionaryWithDictionary:(current application's NSProcessInfo's processInfo()'s environment())
			set extra to click's objectForKey:"env"
			if extra is not missing value then env's addEntriesFromDictionary:extra
			set t to current application's NSTask's alloc()'s init()
			t's setLaunchPath:(argv's objectAtIndex:0)
			t's setArguments:(argv's subarrayWithRange:{location:1, |length|:((argv's |count|()) - 1)})
			t's setEnvironment:env
			try
				t's |launch|()
			end try
		end if
	end if
	set idles to 99
	quit
end userNotificationCenter:didActivateNotification:
