---
title: "Prevention and the Necessity of UX"
date: 2027-01-01
tags: [prevention, ux, secure-by-default]
summary: "Make the right choice painfully (or painlessly) obvious."
draft: false
---

A good chunk of my job at AWS involves finding novel ways to entirely prevent certain classes of security issues. These can generally be thrown in two categorys: "soft" prevention and "hard" prevention strategies:
- Soft Prevention - A prevention feature that gives secure-by-default options, but can be reversed or disabled by the entity you are preventing from doing something (whether a human, an AI agent, whatever).
- Hard Prevention - Something that cannot be trivially reversed by the entity you are imposing the prevention on.

Regardless of the prevention type, something that often takes a backburner in the security space is the *user experience* of said prevention mechanism, and only the security outcome from the prevention mechanism is thought about. In this blog, I'll explain why I believe the UX of a prevention mechanism is *as important* as the security outcome it intends to provide?

## Why does UX matter?

It's natural to take the path of least resistance when performing software engineering duties with expectations and deadlines to meet. A prevention mechanism that takes even 30 extra minutes to bootstrap makes the "let's just do the status quo and see what happens" option look a lot more lucrative.

The solution here is simply making the path of least resistance the secure-by-default method. This can be done in two ways:
- Make the preventative UX better than the default experience.
- Make the default UX *worse* than the preventative experience.

The former is of course preferred over the latter for all parties; there's less hate mail, less blockers, etc. However, if the option is letting a large security risk run rampant or making someone mildly upset due to a security-related deployment failure, we'll take making the default UX worse.


## Making the preventative UX better

Simply put, this means that the preventative option is baked into your system, and results in less configuration needed than default experiences. A couple of real-world examples of this are following.


### Example: CDK Blueprints

An example of a soft prevention mechanism that improves UX over the default experience is CDK blueprints. For those who don't know, AWS' [Cloud Development Kit (CDK)](https://docs.aws.amazon.com/cdk/v2/guide/home.html) is an open-source infrastructure-as-code library for working with CloudFormation stacks in native programming languages (TypeScript, Python, etc) rather than needing to write YAML templates. You define constructs you want to deploy (i.e. an S3 bucket), and the properties ("settings") of said constructs -- such as encryption, versioning, etc.

A couple engineers on my previous team at AWS, SHINE (Security Hub for Innovation and Efficiency), worked on what eventually became the [property injector](https://github.com/aws/aws-cdk-rfcs/blob/main/text/0693-property-injection.md) and [CDK Blueprints](https://docs.aws.amazon.com/cdk/v2/guide/blueprints.html) feature built into the native CDK library.

Previous iterations of this internally used L3 CDK constructs (self-created abstractions of the standard library constructs) to define secure-by-default properties on the underlying L1/L2 constructs. For example, there would be a `SecureBucket` construct to use instead of CDK's native `Bucket` construct. The problem with this is that a builder team would need to entirely migrate all of their constructs over to the L3 equivalent, which was a big lift especially in the pre-LLM age, leading to poor adoption.

Property injection makes this a lot simpler: you design a secure-by-default property "blueprint" for your constructs to use, and if a certain optional property is not defined (such as versioning on an S3 bucket), it would inject the blueprint's "default" value to it. Once the blueprint was created, you'd simply require a couple lines-of-code to apply it on CDK App instantiation, and you're good to go!

We made usage of blueprints applied by default in all new packages, which comes back to the "making preventative UX better" point - usage of blueprints reduced the amount of time builder had to think about property definitions in the first place.


## Making the default UX worse

The more aggressive approach to prevention is to make it more difficult to do the insecure thing in the first place. Of course, this is not as friendly of an outcome as one where you can make the secure piece feel better, and the risks of *not* preventing something must outweigh the pain a builder feels when navigating their way around to find the right (safe) UX.

I would suggest not to use this for "nice-to-have"/"defense-in-depth" strategy cases, but rather "the presence of this risk could result in the demise of my security boundary" case.

### Example: Service Control Policies

Service control policies (SCPs) are a prime example of making a default UX worse to point builders toward the right direction. They are a hard preventative mechanism (from the builder perspective), and can result in ambiguous IAM exceptions such as `a service control policy <random policy resource identifier> denied this action`. It's not too unlikely that someone will be entirely confused by what exactly caused the denial, especially if the denial is done on certain conditions rather than a blanket API denial.

Despite the friction, SCPs are *the* way to tell someone to not do what they are doing in the AWS world. They have been a savior as it pertains to the proliferation of long-lived credentials in the age of AI agents, where hardcoded credential leaks are popping up like crazy, and quick prototyping means grabbing the easiest technology to cram into a credential file -- which happens to often be the long-lived static credentials instead of things like IAM roles and short-lived API keys.

## Conclusion

In conclusion, how a security prevention mechanism will impact a builder is just as important as figuring out how much risk the mechanism prevents.

Effectively, this boils down to:
- Try to make the secure-by-default experience feel BETTER than the normal experience.
- If you can't do that, weigh the true risk of the thing you are preventing. If it is more crucial than defense-in-depth and eliminates that risk, torch the default experience.

Thanks for reading and happy new year! :)
