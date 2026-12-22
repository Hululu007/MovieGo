; Create the desktop shortcut from the installer itself, so it exists after
; an interactive or silent (/S) install alike. MyGO's finish page only offers
; it as a checkbox, which installs without a finish page never see.
!macro customInstall
  CreateShortCut "$DESKTOP\MovieGo.lnk" "$INSTDIR\MovieGo.exe"
!macroend
