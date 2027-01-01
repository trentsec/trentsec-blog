---
title: "Prevention and the Necessity of UX"
date: 2026-12-29
tags: [prevention, ux, secure-by-default]
summary: "Make the right choice painfully (or painlessly) obvious."
draft: true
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

A couple engineers on my old team at AWS, the SHINE (Security Hub for Innovation and Efficiency) team worked on what eventually became the [property injector](https://github.com/aws/aws-cdk-rfcs/blob/main/text/0693-property-injection.md) and [CDK Blueprints](https://docs.aws.amazon.com/cdk/v2/guide/blueprints.html) feature built into the native CDK library.

Previous iterations of this internally used L3 CDK constructs (self-created abstractions of the standard library constructs) to define secure-by-default properties on the underlying L1/L2 constructs. For example, there would be a `SecureBucket` construct to use instead of CDK's native `Bucket` construct. The problem with this is that a builder team would need to entirely migrate all of their constructs over to the L3 equivalent, which was a big lift especially in the pre-LLM age, leading to poor adoption.

Property injection makes this a lot simpler: you design a secure-by-default property "blueprint" for your constructs to use, and if a certain optional property is not defined (such as versioning on an S3 bucket), it would inject the blueprint's "default" value to it. Once the blueprint was created, you'd simply require a couple lines-of-code to apply it on CDK App instantiation, and you're good to go!

We made usage of blueprints applied by default in all new packages, which comes back to the "making preventative UX better" point - usage of blueprints reduced the amount of time builder had to think about property definitions in the first place.


## Making the default UX worse

The more aggressive approach to prevention is to make it more difficult to do the 

### Example: Service Control Policies


