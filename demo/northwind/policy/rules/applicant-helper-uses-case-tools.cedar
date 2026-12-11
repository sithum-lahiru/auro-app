// Names the Applicant helper alone, so other vendor agents still only read.
@id("applicant-helper-uses-case-tools")
@rule("The Applicant helper may call the case system's tools for the person it acts for.")
permit (principal == vendor_agent::"applicant-helper", action == Action::"call", resource)
when { resource in [tool::"case-system.search-cases", tool::"case-system.update-case"] };
